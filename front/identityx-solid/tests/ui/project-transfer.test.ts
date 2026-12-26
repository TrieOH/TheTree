import { afterEach, expect, it, vi } from "vitest";
import type { Project } from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";
import { projectKeys } from "@/features/projects/api/query-keys";
import { organizationKeys } from "@/features/organizations/api/query-keys";
import { planTransfer, transferCandidates, transferDestinations } from "@/features/projects/model/transfer";
import { cancelPendingProjectTransfer, transferProjectOwnership } from "@/features/projects/api/mutations";

const transfer = vi.hoisted(() => vi.fn());
vi.mock("@trieoh/identityx-api", () => ({
  transferProject: transfer,
  cancelProjectTransfer: vi.fn().mockResolvedValue({ status: 204 }),
}));

const project = { id: "p", owner_id: "current", organization_id: null } as Project;
const input = { target_actor_id: "next" };
const key = projectKeys.transfer(project.id);
const pending = { id: "request", expires_at: "2027-01-01T00:00:00Z" };

afterEach(() => appQueryClient.clear());

it("shows the pending request immediately without changing the current owner", async () => {
  appQueryClient.setQueryData(key, null);
  appQueryClient.setQueryData(projectKeys.detail(project.id), project);
  transfer.mockResolvedValueOnce({
    status: 200, data: { ...project, pending_transfer: pending },
  });
  await transferProjectOwnership(project, input);
  expect(appQueryClient.getQueryData(key)).toEqual(pending);
  expect(appQueryClient.getQueryData(projectKeys.detail(project.id))).toEqual(project);
});

it("clears the pending request and updates the project on immediate transfer", async () => {
  appQueryClient.setQueryData(key, pending);
  const updated = { ...project, owner_id: "next", pending_transfer: null };
  transfer.mockResolvedValueOnce({ status: 200, data: updated });
  await transferProjectOwnership(project, input);
  expect(appQueryClient.getQueryData(key)).toBeNull();
  expect(appQueryClient.getQueryData(projectKeys.detail(project.id))).toEqual(updated);
});

it("keeps legal identity on a move and clears it only when the owner changes", async () => {
  const identity = projectKeys.legalIdentity(project.id);
  const verification = projectKeys.verification(project.id);
  appQueryClient.setQueryData(identity, { legal_name: "Test" });
  appQueryClient.setQueryData(verification, { verified: true });
  const moved = { ...project, organization_id: "org", pending_transfer: null };
  transfer.mockResolvedValueOnce({ status: 200, data: moved });
  await transferProjectOwnership(project, { target_organization_id: "org" });
  expect(appQueryClient.getQueryData(identity)).toEqual({ legal_name: "Test" });
  expect(appQueryClient.getQueryState(verification)?.isInvalidated).toBe(false);

  transfer.mockResolvedValueOnce({
    status: 200, data: { ...project, owner_id: "next", pending_transfer: null },
  });
  await transferProjectOwnership(moved, input);
  expect(appQueryClient.getQueryData(identity)).toBeUndefined();
  expect(appQueryClient.getQueryState(verification)?.isInvalidated).toBe(true);
});

it("does not let an earlier lookup restore a cancelled request", async () => {
  const lookup = Promise.withResolvers<typeof pending>();
  const inFlight = appQueryClient.query({
    queryKey: key,
    queryFn: () => lookup.promise,
  }).catch(() => undefined);
  await cancelPendingProjectTransfer(project.id);
  lookup.resolve(pending);
  await inFlight;
  expect(appQueryClient.getQueryData(key)).toBeNull();
});

it("moves a project between organization lists without duplicating it", async () => {
  const before = { ...project, organization_id: "old" };
  const after = { ...project, organization_id: "new", pending_transfer: null };
  const oldKey = organizationKeys.projects("old");
  const newKey = organizationKeys.projects("new");
  appQueryClient.setQueryData(oldKey, [before]);
  appQueryClient.setQueryData(newKey, [before]);
  transfer.mockResolvedValueOnce({ status: 200, data: after });
  await transferProjectOwnership(before, { target_organization_id: "new" });
  expect(appQueryClient.getQueryData(oldKey)).toEqual([]);
  expect(appQueryClient.getQueryData(newKey)).toEqual([after]);
});

it("only prepares requests for available destinations with a valid owner", () => {
  const org = { id: "new", role: "owner", name: "New", slug: "new" } as const;
  const options = transferDestinations("old", [
    org, { ...org, id: "old" }, { ...org, id: "limited", role: "member" },
  ]);
  expect(options.map((item) => item.value)).toEqual(["personal", "other", "new"]);
  expect(planTransfer("limited", options)).toBeUndefined();
  expect(planTransfer("other", options, "me")).toBeUndefined();
  expect(planTransfer("personal", options)).toBeUndefined();
  expect(planTransfer("personal", options, "me")?.input).toEqual({ target_actor_id: "me" });
  expect(planTransfer("new", options)?.input).toEqual({ target_organization_id: "new" });
  const person = { id: "next", name: "Next" };
  const plan = planTransfer("other", options, "me", person);
  expect(plan?.input).toEqual({ target_actor_id: "next" });
  expect(plan?.description).toContain("Next");
  expect(transferCandidates([], person, person, "me", "owner")).toEqual([person]);
  expect(transferCandidates([], person, null, "me", "next")).toEqual([]);
});
