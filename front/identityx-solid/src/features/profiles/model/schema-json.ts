import { Predicate } from "effect";

export function parseSchemaJson(text: string) {
  try {
    const value: unknown = JSON.parse(text);
    return Predicate.isObject(value)
      ? { valid: true as const, value, message: "" }
      : { valid: false as const, message: "Root value must be a JSON object." };
  } catch (error) {
    const message = error instanceof Error ? error.message : "Invalid JSON";
    return { valid: false as const, message };
  }
}
