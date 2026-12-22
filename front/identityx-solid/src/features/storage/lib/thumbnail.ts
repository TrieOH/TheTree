import { encodeWebP, isRasterImageType } from "@trieoh/front-core/storage/browser";
import { MAX_IMAGE_INPUT_BYTES } from "@trieoh/front-core/storage/limits";

export const avatarInputError = "Choose a PNG, JPEG or WebP file up to 10 MiB.";

export function isAvatarInputFile(file: File): boolean {
  return isRasterImageType(file.type) && file.size <= MAX_IMAGE_INPUT_BYTES;
}

export function createSquareWebpThumbnail(file: Blob, size = 256, quality = 0.84) {
  return encodeWebP(file, { squareSize: size, quality });
}
