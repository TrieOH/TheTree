import { expect, test } from "bun:test";
import {
  canChangeMember,
  invitationRole,
  invitationRoles,
} from "../src/features/organizations/model/organization";

test("ninguém é convidado como proprietário", () => {
  expect(invitationRoles).not.toContain("owner");
  expect(invitationRole("owner")).toBe("member");
});
test("ninguém muda o proprietário nem a si, e um administrador só o proprietário muda", () => {
  const owner = { id: "o", owner: true, admin: true };
  const admin = { id: "a", owner: false, admin: true };
  const member = (member_id: string, role: "owner" | "admin" | "member") => ({
    member_id,
    role,
  });
  expect(canChangeMember(member("m", "member"), admin)).toBe(true);
  expect(canChangeMember(member("b", "admin"), admin)).toBe(false);
  expect(canChangeMember(member("b", "admin"), owner)).toBe(true);
  expect(canChangeMember(member("o", "owner"), admin)).toBe(false);
  expect(canChangeMember(member("a", "admin"), admin)).toBe(false);
  expect(
    canChangeMember(member("m", "member"), {
      id: "x",
      owner: false,
      admin: false,
    }),
  ).toBe(false);
});
