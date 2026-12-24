export const MAX_IMAGE_INPUT_BYTES = 10 * 1024 * 1024;

export function resolveImageMaxSize(raw: string | undefined, fallback: number): number {
  const size = Number(raw?.trim());
  return Number.isSafeInteger(size) && size > 0 ? size : fallback;
}

export function resolveImageAllowedTypes(raw: string | undefined): readonly string[] {
  const types = raw?.split(",").map((type) => type.trim()).filter(Boolean);
  return types?.length ? types : ["image/webp"];
}

export function resolveSignedUploadExpiry(raw: string | undefined): number {
  const seconds = Number(raw?.trim());
  return Number.isInteger(seconds) && seconds > 0 && seconds <= 604_800
    ? seconds
    : 300;
}
