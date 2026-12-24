import { encodeWebP, isRasterImageType, postImageForModeration, putSignedUpload } from "@trieoh/front-core/storage/browser";
import { SIGNED_UPLOAD_PATH } from "@trieoh/front-core/storage/routes";
import { withSpan } from "@trieoh/front-core/tracing/browser";
import type {
  StoragePreprocessResponse,
  StorageUploadRequest,
  StorageUploadResponse,
} from "../model";

const UPLOAD_WEBP_QUALITY = 0.88;
const MODERATION_MAX_EDGE = 448;
const MODERATION_WEBP_QUALITY = 0.82;
const IMAGE_PREPROCESS_TIMEOUT_MS = 30_000;

export class StorageImageError extends Error {
  constructor(
    message: string,
    readonly code: string,
    readonly status?: number,
  ) {
    super(message);
    this.name = "StorageImageError";
  }
}

export async function convertToWebP(
  file: File,
  maxEdge = Infinity,
  quality = UPLOAD_WEBP_QUALITY,
): Promise<File> {
  if (!isRasterImageType(file.type)) {
    throw new StorageImageError(
      "Formato de imagem não suportado. Use PNG, JPG ou WebP.",
      "UNSUPPORTED_IMAGE_TYPE",
      400,
    );
  }
  if (maxEdge === Infinity && file.type === "image/webp") return file;

  try {
    const blob = await encodeWebP(file, { maxEdge, quality });
    if (blob === file) return file;

    const baseName = file.name.replace(/\.[^.]+$/, "") || "image";
    return new File([blob], `${baseName}.webp`, {
      type: blob.type,
      lastModified: file.lastModified,
    });
  } catch {
    throw new StorageImageError(
      "Não foi possível converter a imagem para WebP.",
      "IMAGE_CONVERSION_FAILED",
      422,
    );
  }
}

export async function preprocessImageUpload(
  file: File,
  path?: string,
  idempotencyKey?: string,
  maxUploadEdge?: number,
): Promise<string> {
  return withSpan("action:image-preprocess", async () => {
    const uploadFile = await convertToWebP(file, maxUploadEdge);
    const moderationFile = await convertToWebP(
      uploadFile,
      MODERATION_MAX_EDGE,
      MODERATION_WEBP_QUALITY,
    );
    let res: Response;
    const controller = new AbortController();
    const timeout = globalThis.setTimeout(
      () => controller.abort(),
      IMAGE_PREPROCESS_TIMEOUT_MS,
    );
    try {
      res = await postImageForModeration(uploadFile, {
        path: path || undefined,
        idempotencyKey: idempotencyKey || undefined,
        moderationFile: moderationFile === uploadFile ? undefined : moderationFile,
      }, { signal: controller.signal });
    } catch {
      throw new StorageImageError(
        "Não foi possível conectar ao servidor.",
        "NETWORK_ERROR",
      );
    } finally {
      globalThis.clearTimeout(timeout);
    }

    if (!res.ok) {
      const errorData = (await res.json().catch(() => ({}))) as {
        error?: string;
      };
      throw new StorageImageError(
        errorData.error ?? "Não foi possível processar a imagem.",
        `STORAGE_HTTP_${res.status}`,
        res.status,
      );
    }

    const data: StoragePreprocessResponse = await res.json();
    if (!data.approved || !data.key) {
      throw new StorageImageError(
        "A imagem não foi aprovada pela moderação.",
        "MODERATION_REJECTED",
        422,
      );
    }

    return data.key;
  });
}

export const uploadFile = async (file: File, path?: string): Promise<string> =>
  withSpan("action:file-upload", async () => {
    const image = await convertToWebP(file);
    const filename = path
      ? `${path}/${Date.now()}-${image.name}`
      : `${Date.now()}-${image.name}`;

    const uploadPayload: StorageUploadRequest = {
      filename,
      contentType: image.type,
      size: image.size,
    };

    const uploadRes = await fetch(SIGNED_UPLOAD_PATH, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(uploadPayload),
    });

    if (!uploadRes.ok) {
      const errorData: { error?: string } = await uploadRes.json();
      throw new Error(errorData.error ?? "Failed to get upload URL");
    }
    const { uploadUrl, key }: StorageUploadResponse =
      await uploadRes.json();

    if (!key) throw new Error("Storage response is missing the object key");

    const putRes = await putSignedUpload(uploadUrl, image, { "Content-Type": image.type });

    if (!putRes.ok) throw new Error("Failed to upload file");

    return key;
  });
