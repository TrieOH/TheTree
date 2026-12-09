import type { EditionI } from ".";

export function editionSearch(search: Record<string, unknown>): { edition?: string } {
  return { edition: typeof search.edition === "string" ? search.edition : undefined };
}

/** Explicit selections never fall back to a different edition. */
export function selectPublicEdition<T extends Pick<EditionI, "id" | "starts_at" | "ends_at">>(editions: T[], editionId?: string, now = Date.now()) {
  if (editionId) return editions.find((edition) => edition.id === editionId);
  const sorted = [...editions].sort((a, b) => a.starts_at.localeCompare(b.starts_at));
  return sorted.find((edition) => Date.parse(edition.starts_at) <= now && Date.parse(edition.ends_at) >= now)
    ?? sorted.find((edition) => Date.parse(edition.starts_at) > now)
    ?? sorted.at(-1);
}
