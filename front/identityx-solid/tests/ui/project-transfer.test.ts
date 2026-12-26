import { afterEach, expect, it, vi } from "vitest";
import type { Project } from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";
import { projectKeys } from "@/features/projects/api/query-keys";
import { transferProjectOwnership } from "@/features/projects/api/mutations";

const transfer = vi.hoisted(() => vi.fn());
vi.mock("@trieoh/identityx-api", () => ({ transferProject: transfer }));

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
