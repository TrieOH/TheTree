/** Short label for compact event thumbnails without artwork. */
export function eventMonogram(name: string, acronym?: string | null): string {
  const words = (acronym?.trim() || name.trim()).match(/[\p{L}\p{N}]+/gu) ?? [];
  const label = words.length > 1
    ? words.slice(0, 3).map((word) => Array.from(word)[0]).join("")
    : words[0] ?? "EV";
  return Array.from(label.toLocaleUpperCase("pt-BR")).slice(0, 3).join("");
}
