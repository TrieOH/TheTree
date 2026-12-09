const normalize = (text: string) =>
  text
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .toLowerCase();

/** Case- and accent-insensitive match on an event's name and acronym. */
export const matchesEventQuery = (
  event: { full_name: string; acronym?: string | null },
  query: string | undefined,
) => {
  const term = normalize(query?.trim() ?? "");
  if (!term) return true;
  return normalize(`${event.full_name} ${event.acronym ?? ""}`).includes(term);
};
