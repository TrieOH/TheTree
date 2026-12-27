/** Store a relative key or an external URL. Empty text clears a photo. */
export function imageReference(value: string): string;
export function imageReference(value?: string | null): string | null | undefined;
export function imageReference(value?: string | null) {
  if (value == null) return value;
  const path = value.trim();
  if (path.startsWith("//")) return `https:${path}`;
  return path.replace(/^\//, "");
}

/**
 * Resolves a stored image path (or external/legacy absolute URL) to a publicly accessible URL.
 *
 * - Returns empty string for falsy/empty input.
 * - Leaves absolute URLs (http://, https://), protocol-relative (//), data URIs, and blob URLs untouched.
 * - Prepends the public storage base URL (from VITE_STORAGE_URL) to relative paths.
 */
export function resolveStorageUrl(pathOrUrl: string | null | undefined): string {
  if (!pathOrUrl) return "";
  const trimmed = pathOrUrl.trim();
  if (!trimmed) return "";

  // If already absolute or local blob/data URL, keep as is
  if (/^(https?:|data:|blob:|\/\/)/i.test(trimmed)) {
    return trimmed;
  }

  const rawBase =
    typeof import.meta !== "undefined" && import.meta.env
      ? (import.meta.env.VITE_STORAGE_URL || "")
      : "";

  const base = String(rawBase).trim().replace(/\/+$/, "");
  const cleanPath = imageReference(trimmed);

  return base ? `${base}/${cleanPath}` : `/${cleanPath}`;
}
