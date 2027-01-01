import { describe, expect, test } from "bun:test";
import {
  canChangePassword,
  missingAddress,
  passwordRules,
  sameEmail,
} from "../src/features/account/model/security";

const unmet = (text: string) =>
  passwordRules.filter((rule) => !rule.met(text)).map((rule) => rule.label);

describe("a new password", () => {
  test("says each thing that is still missing", () => {
    expect(unmet("")).toHaveLength(4);
    expect(unmet("abcdefgh")).toEqual([
      "Uma letra maiúscula",
      "Um número",
      "Um símbolo",
    ]);
    expect(unmet("Ábcdefg1€")).toEqual([]);
  });
  test("needs the current one, every rule and the same text twice", () => {
    const form = { current: "old", next: "Abcdef1!", again: "Abcdef1!" };
    expect(canChangePassword(form)).toBe(true);
    expect(canChangePassword({ ...form, current: "" })).toBe(false);
    expect(canChangePassword({ ...form, again: "Abcdef1" })).toBe(false);
    expect(
      canChangePassword({ ...form, next: "abcdef1!", again: "abcdef1!" }),
    ).toBe(false);
  });
});

test("an address is the same whatever its case", () => {
  expect(sameEmail(" Marina@Example.com ", "marina@example.com")).toBe(true);
  expect(sameEmail("marina@example.com", "maria@example.com")).toBe(false);
});

test("a half confirmed change says which address is left", () => {
  const half = { completed: false, old_confirmed: false, new_confirmed: false };
  expect(missingAddress({ ...half, old_confirmed: true })).toBe("novo");
  expect(missingAddress({ ...half, new_confirmed: true })).toBe("atual");
});
