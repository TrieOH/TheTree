import { IMAGE_PREPROCESS_PATH } from "./routes";

export const IMAGE_INPUT_TYPES = ["image/png", "image/jpeg", "image/webp"] as const;
export type RasterImageType = (typeof IMAGE_INPUT_TYPES)[number];

export function isRasterImageType(value: string): value is RasterImageType {
  return IMAGE_INPUT_TYPES.some((type) => type === value);
}

type WebPOptions = {
  quality?: number;
} & (
  | { maxEdge?: number; squareSize?: never }
  | { squareSize: number; maxEdge?: never }
);

/** Encode a bounded image or a centered square crop, preserving transparency. */
export function encodeWebP(image: Blob, options: WebPOptions = {}): Promise<Blob> {
  return encodeImage(image, "image/webp", options);
}

export async function encodeImage(
  image: Blob,
  type: RasterImageType,
  options: WebPOptions = {},
): Promise<Blob> {
  const { maxEdge = Infinity, squareSize, quality = 0.88 } = options;
  if (image.type === type && squareSize === undefined && maxEdge === Infinity) {
    return image;
  }

  const canvas = document.createElement("canvas");
  const bitmap = await createImageBitmap(image);
  try {
    const scale = Math.min(1, maxEdge / Math.max(bitmap.width, bitmap.height));
    const crop = squareSize === undefined ? undefined : Math.min(bitmap.width, bitmap.height);
    if (crop === undefined && scale === 1 && image.type === type) return image;

    canvas.width = squareSize ?? Math.max(1, Math.round(bitmap.width * scale));
    canvas.height = squareSize ?? Math.max(1, Math.round(bitmap.height * scale));
    const context = canvas.getContext("2d");
    if (!context) throw new Error("Canvas 2D context unavailable");

    const width = crop ?? bitmap.width;
    const height = crop ?? bitmap.height;
    context.drawImage(
      bitmap,
      (bitmap.width - width) / 2,
      (bitmap.height - height) / 2,
      width,
      height,
      0,
      0,
      canvas.width,
      canvas.height,
    );
  } finally {
    bitmap.close();
  }

  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, type, quality));
  if (blob?.type !== type) throw new Error(`Encoding unavailable for ${type}`);
  return blob;
}

/** Posts multipart image data to the app's Worker, using its same-origin session. */
export function postImageForModeration(
  image: Blob,
  fields: Record<string, string | Blob | undefined>,
  options: { filename?: string; signal?: AbortSignal } = {},
): Promise<Response> {
  const body = new FormData();
  if (options.filename) body.append("file", image, options.filename);
  else body.append("file", image);
  for (const [name, value] of Object.entries(fields)) {
    if (value !== undefined) body.append(name, value);
  }
  return fetch(IMAGE_PREPROCESS_PATH, {
    method: "POST",
    credentials: "same-origin",
    body,
    signal: options.signal,
  });
}

/** Uploads bytes to a presigned object URL without forwarding the app session. */
export function putSignedUpload(url: string, file: Blob, headers: HeadersInit): Promise<Response> {
  return fetch(url, {
    method: "PUT",
    credentials: "omit",
    redirect: "error",
    headers,
    body: file,
  });
}
