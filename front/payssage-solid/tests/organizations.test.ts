import { expect, test } from "bun:test";
import {
  canChangeMember,
  organizationSchema,
  invitationRoles,
} from "../src/features/organizations/model/organization";
import { organizationKeys } from "../src/shared/lib/query-keys";

test("o identificador da organização segue o contrato do Payssage", () => {
  const valid = (slug: string) =>
    organizationSchema.safeParse({ name: "Laboratório", slug }).success;
  expect(valid("lab_2026-2")).toBe(true);
  for (const slug of ["a", "-org", "espaço", "ORG", "org_", "x".repeat(40)])
    expect(valid(slug)).toBe(false);
});
test("ninguém é convidado como proprietário", () => {
  expect(invitationRoles).not.toContain("owner");
});
test("o cache de membros e convites separa organizações e contas", () => {
  expect(organizationKeys.members("a", "one")).not.toEqual(
    organizationKeys.members("a", "two"),
  );
  expect(organizationKeys.members("a", "one")).not.toEqual(
    organizationKeys.members("b", "one"),
  );
  expect(organizationKeys.invitations("a")).not.toEqual(
    organizationKeys.invitations("b"),
  );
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
test("os convites enviados não se misturam com os recebidos", () => {
  expect(organizationKeys.openInvitations("a", "one")).not.toEqual(
    organizationKeys.openInvitations("a", "two"),
  );
  expect(organizationKeys.openInvitations("a", "one")).not.toEqual(
    organizationKeys.invitations("a"),
  );
});
