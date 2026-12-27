import { validateImageFileSync } from "@trieoh/front-core/storage/profile-upload";

export const avatarInputError = "Choose a PNG, JPEG or WebP file up to 10 MiB.";

export function isAvatarInputFile(file: File): boolean {
  return validateImageFileSync(file).ok;
}
