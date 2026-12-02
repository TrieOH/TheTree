import { createSignal } from "solid-js";
import type { ServiceId } from "@/features/catalog/services";

// Variables for the try-it panel, used as {{NAME}} in the base URL, the
// credential, parameters and the body. Saved in this browser, one list per
// service (each API has its own URL). API_URL starts empty: the portal never
// names a real host, and whoever runs the API decides its URL.

export type Vars = [name: string, value: string][];

const key = (service: ServiceId) => `api-vars:${service}`;
const DEFAULTS: Vars = [["API_URL", ""]];

function read(service: ServiceId): Vars {
  try {
    const saved = JSON.parse(window.localStorage.getItem(key(service)) ?? "null") as unknown;
    if (Array.isArray(saved)) return saved.filter((row) => Array.isArray(row) && row.length === 2) as Vars;
  } catch {
    // Unreadable or blocked storage: start from the defaults.
  }
  return DEFAULTS.map(([name, value]) => [name, value]);
}

const [all, setAll] = createSignal<Partial<Record<ServiceId, Vars>>>({}, { name: "try-vars" });

export function varsOf(service: ServiceId): Vars {
  return all()[service] ?? read(service);
}

export function setVars(service: ServiceId, vars: Vars) {
  setAll((current) => ({ ...current, [service]: vars }));
  try {
    window.localStorage.setItem(key(service), JSON.stringify(vars));
  } catch {
    // Storage can be blocked; the variables then last for this page only.
  }
}

export const resetVars = (service: ServiceId) => setVars(service, DEFAULTS.map(([name, value]) => [name, value]));

const VAR = /\{\{\s*([A-Za-z_]\w*)\s*\}\}/g;

const mapOf = (vars: Vars) =>
  Object.fromEntries(vars.filter(([name]) => name.trim()).map(([name, value]) => [name.trim(), value]));

/** `{{NAME}}` replaced by its value; unknown names stay as written. */
export function resolveVars(text: string, vars: Vars): string {
  const map = mapOf(vars);
  return text.replace(VAR, (whole, name: string) => (name in map ? map[name] : whole));
}

/** The first `{{NAME}}` in the text that isn't a variable. */
export function unknownVar(text: string, vars: Vars): string | null {
  const map = mapOf(vars);
  for (const match of text.matchAll(VAR)) if (!(match[1] in map)) return match[1];
  return null;
}
