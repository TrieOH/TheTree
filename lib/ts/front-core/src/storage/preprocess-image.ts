import { encodeImage, encodeWebP, isRasterImageType, postImageForModeration } from "./browser";
import { withSpan } from "../tracing/browser";

import type { StoragePreprocessResponse } from "./types";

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
  field?: "pfpUrl" | "bannerUrl",
): Promise<string> {
  return withSpan("action:image-preprocess", async () => {
    let uploadFile = await convertToWebP(file, maxUploadEdge);
    let moderationFile = field ? uploadFile : await convertToWebP(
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
      const post = () => postImageForModeration(uploadFile, {
        field,
        path: path || undefined,
        idempotencyKey: idempotencyKey || undefined,
        moderationFile: moderationFile === uploadFile ? undefined : moderationFile,
      }, { signal: controller.signal });
      res = await post();
      if (res.status === 400) {
        const error = await res.clone().json().catch(() => null) as { allowedTypes?: string[] } | null;
        const type = Array.isArray(error?.allowedTypes) ? error.allowedTypes.find(isRasterImageType) : undefined;
        if (type && type !== uploadFile.type) {
          const encoded = await encodeImage(uploadFile, type);
          const preview = moderationFile === uploadFile ? undefined : await encodeImage(moderationFile, type);
          uploadFile = new File([encoded], uploadFile.name.replace(/\.webp$/i, type === "image/png" ? ".png" : ".jpg"), { type });
          moderationFile = preview ? new File([preview], uploadFile.name, { type }) : uploadFile;
          res = await post();
        }
      }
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
        data.error ?? "A imagem não foi aprovada pela moderação.",
        "MODERATION_REJECTED",
        422,
      );
    }

    return data.key;
  });
}

