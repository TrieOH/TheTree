import { AuditAction } from "@trieoh/identityx-api/schemas";

const acronyms: Record<string, string> = { api: "API", oauth: "OAuth" };

/** `api_key.created` reads "API key created". New actions need no change here. */
export function auditActionLabel(action: string): string {
  const words = action.split(/[._]/).map((word) => acronyms[word] ?? word);
  const label = words.join(" ");
  return label.charAt(0).toUpperCase() + label.slice(1);
}

export const auditActionOptions = [
  { value: "", label: "All events" },
  ...Object.values(AuditAction).map((action) => ({
    value: action as string,
    label: auditActionLabel(action),
  })),
];

const browsers = [
  [/Edg\//, "Edge"],
  [/OPR\//, "Opera"],
  [/Firefox\//, "Firefox"],
  [/Chrome\//, "Chrome"],
  [/Safari\//, "Safari"],
] as const;

const systems = [
  [/Android/, "Android"],
  [/iPhone|iPad/, "iOS"],
  [/Windows/, "Windows"],
  [/Mac OS X/, "macOS"],
  [/Linux/, "Linux"],
] as const;

/** "Chrome on Linux" for a browser, or what the client called itself. */
export function clientLabel(userAgent: string): string {
  const browser = browsers.find(([pattern]) => pattern.test(userAgent))?.[1];
  const system = systems.find(([pattern]) => pattern.test(userAgent))?.[1];
  if (!browser) return userAgent;
  return system ? `${browser} on ${system}` : browser;
}
