import { createSignal } from "solid-js";
import { isPublic, type ApiOperation } from "./model";

export type ChipKind = "access" | "cache" | "method";

/** The chips, by kind: within a kind any chip matches; across kinds all must. */
export const CHIPS: { title: string; kind: ChipKind; chips: { value: string; label: string }[] }[] = [
  {
    title: "Access",
    kind: "access",
    chips: [
      { value: "public", label: "Public" },
      { value: "token", label: "Needs auth" },
    ],
  },
  {
    title: "Caching",
    kind: "cache",
    chips: [
      { value: "cached", label: "Cached" },
      { value: "live", label: "Not cached" },
    ],
  },
];

export function createFilter() {
  const [query, setQuery] = createSignal("", { name: "api-filter-query" });
  const [chips, setChips] = createSignal<Record<ChipKind, string[]>>(
    { access: [], cache: [], method: [] },
    { name: "api-filter-chips" },
  );
  const q = () => query().trim().toLowerCase();
  const chipCount = () => Object.values(chips()).reduce((n, list) => n + list.length, 0);
  const filtering = () => !!q() || chipCount() > 0;
  const matches = (op: ApiOperation) => {
    const c = chips();
    if (c.access.length && !c.access.includes(isPublic(op) ? "public" : "token")) return false;
    if (c.cache.length && !c.cache.includes(op.cache ? "cached" : "live")) return false;
    if (c.method.length && !c.method.includes(op.method)) return false;
    return !q() || `${op.summary} ${op.path} ${op.method}`.toLowerCase().includes(q());
  };
  const toggleChip = (kind: ChipKind, value: string) =>
    setChips((current) => ({
      ...current,
      [kind]: current[kind].includes(value) ? current[kind].filter((v) => v !== value) : [...current[kind], value],
    }));
  const clear = () => {
    setQuery("");
    setChips({ access: [], cache: [], method: [] });
  };
  return { query, setQuery, q, chips, toggleChip, chipCount, filtering, matches, clear };
}

export type Filter = ReturnType<typeof createFilter>;
