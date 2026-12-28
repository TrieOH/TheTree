import { expect, test } from "bun:test";
import {
  authTokenSearchSchema,
  callbackSearchSchema,
  decodeProvider,
} from "../src/features/auth/model/search";

test("verificação e recuperação aceitam somente tokens de texto ou ausentes", () => {
  expect(authTokenSearchSchema.parse({ token: "abc" })).toEqual({
    token: "abc",
  });
  expect(authTokenSearchSchema.parse({})).toEqual({});
  expect(authTokenSearchSchema.safeParse({ token: ["abc"] }).success).toBe(
    false,
  );
});

test("o callback permite cancelamento sem código e valida os parâmetros recebidos", () => {
  const query = { code: "abc", state: "xyz" };
  expect(callbackSearchSchema.parse(query)).toEqual(query);
  expect(callbackSearchSchema.parse({ error: "access_denied" })).toEqual({});
  expect(callbackSearchSchema.safeParse({ code: 123 }).success).toBe(false);
  expect(callbackSearchSchema.safeParse({ state: {} }).success).toBe(false);
});

test("o callback aceita apenas provedores do login social", () => {
  expect(decodeProvider("google")).toBe("google");
  expect(decodeProvider("github")).toBe("github");
  expect(() => decodeProvider("other")).toThrow();
});
