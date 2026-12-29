const avatarTypes: Readonly<Record<string, string>> = {
  webp: "image/webp",
  png: "image/png",
  jpg: "image/jpeg",
};

export const supportedAvatarTypes = Object.values(avatarTypes);

export function avatarContentType(extension: string): string | undefined {
  return Object.hasOwn(avatarTypes, extension)
    ? avatarTypes[extension]
    : undefined;
}

export function detectAvatarExtension(bytes: ArrayBuffer): string | undefined {
  const header = new Uint8Array(bytes, 0, Math.min(bytes.byteLength, 16));
  if (header[0] === 0xff && header[1] === 0xd8 && header[2] === 0xff)
    return "jpg";
  const pngMagic = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];
  if (pngMagic.every((byte, index) => header[index] === byte)) return "png";

  const text = new TextDecoder().decode(header);
  if (text.startsWith("RIFF") && text.slice(8).startsWith("WEBPVP8"))
    return "webp";
}
export async function avatarKey(file: File) {
  const bytes = await file.arrayBuffer();
  const extension = detectAvatarExtension(bytes);
  if (!extension || avatarContentType(extension) !== file.type)
    throw new Error("Invalid avatar format");

  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", bytes));
  const hash = Array.from(digest, (byte) =>
    byte.toString(16).padStart(2, "0"),
  ).join("");
  return `avatars/${hash}.${extension}`;
}
