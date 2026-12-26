import { expect, it } from "vitest";
import {
  canInviteMember,
  canManageMember,
  transferableOrganizationId,
} from "@/features/admin/shell/member-permissions";
import { httpMessage } from "@/features/admin/shell/errors";

const owner = { actor_id: "primary", role: "owner" } as const;
const admin = { actor_id: "admin", role: "admin" } as const;
const member = { actor_id: "member", role: "member" } as const;

it("lets an admin manage only regular members", () => {
  expect(canManageMember(admin, member, "primary")).toBe(true);
  expect(canManageMember(admin, { ...admin, actor_id: "peer" }, "primary")).toBe(false);
  expect(canManageMember(admin, { ...owner, actor_id: "other" }, "primary")).toBe(false);
  expect(canManageMember(member, admin, "primary")).toBe(false);
});

it("lets owners manage admins and secondary owners but protects the primary owner", () => {
  const other = { ...owner, actor_id: "other" };
  expect(canManageMember(owner, admin, "primary")).toBe(true);
  expect(canManageMember(owner, other, "primary")).toBe(true);
  expect(canManageMember(other, owner, "primary")).toBe(false);
  expect(canManageMember(owner, other, undefined)).toBe(false);
});

it("protects inherited roles and prevents self-management", () => {
  expect(canManageMember(owner, { ...member, inherited: true }, "primary")).toBe(false);
  expect(canManageMember(owner, owner, "other")).toBe(false);
  expect(canManageMember(undefined, member, "primary")).toBe(false);
});

it("distinguishes revoked invitation authority from unrelated conflicts", () => {
  const envelope = { code: 409, error_id: "invitation-no-longer-valid" };
  expect(httpMessage({ envelope })).toContain("Ask an admin");
  expect(httpMessage(envelope)).toContain("Ask an admin");
  expect(httpMessage({
    envelope: {
      code: 409, error_id: "already-project-member", message: "Already a member.",
    }
  })).toBe("Already a member.");
});

it("restricts invitations to confirmed managers and owner invitations to owners", () => {
  for (const role of ["member", "admin", "owner"] as const) {
    expect(canInviteMember(undefined, role)).toBe(false);
    expect(canInviteMember("member", role)).toBe(false);
    expect(canInviteMember("admin", role)).toBe(role !== "owner");
    expect(canInviteMember("owner", role)).toBe(true);
  }
});

it("shows organization transfer only for a confirmed owner and a different member", () => {
  const org = { organizationId: "org", ownerId: "owner" };
  expect(transferableOrganizationId({ organizationId: "org" }, undefined, "other")).toBeUndefined();
  expect(transferableOrganizationId(org, "admin", "other")).toBeUndefined();
  expect(transferableOrganizationId(org, "owner", "owner")).toBeUndefined();
  expect(transferableOrganizationId({ ownerId: "owner" }, "owner", "other")).toBeUndefined();
  expect(transferableOrganizationId(org, "owner", "other")).toBe("org");
});
