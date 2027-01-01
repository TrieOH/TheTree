import { afterEach, expect, it, vi } from "vitest";
import { markOneRead } from "@/features/admin/api/notifications";
import { notificationKeys } from "@/features/admin/api/query-keys";
import { projectKeys } from "@/features/projects/api/query-keys";
import { banProjectActor, unbanProjectActor } from "@/features/projects/api/mutations";
import { appQueryClient as client } from "@/shared/lib/query-client";

const api = vi.hoisted(() => ({
  markNotificationRead: vi.fn(),
  banProjectUser: vi.fn(),
  unbanProjectUser: vi.fn(),
}));
vi.mock("@trieoh/identityx-api", () => api);

afterEach(() => {
  client.clear();
  vi.restoreAllMocks();
});

it("uses the returned notification and adjusts the unread count across pages", async () => {
  const first = notificationKeys.page(0);
  const second = notificationKeys.page(10);
  const item = { id: "id", read_at: null };
  const read = { ...item, read_at: "2026-01-01" };
  client.setQueryData(first, { items: [item], unread_count: 2 });
  client.setQueryData(second, { items: [], unread_count: 2 });
  api.markNotificationRead.mockResolvedValue({ status: 200, data: read });
  await markOneRead("id");
  expect(client.getQueryData(first)).toEqual({ items: [read], unread_count: 1 });
  expect(client.getQueryData(second)).toEqual({ items: [], unread_count: 1 });
  expect(client.getQueryState(first)?.isInvalidated).toBe(false);
  expect(client.getQueryState(second)?.isInvalidated).toBe(false);
  await markOneRead("id");
  expect(client.getQueryState(first)?.isInvalidated).toBe(true);
  expect(client.getQueryData(first)).toMatchObject({ unread_count: 1 });
});

it("keeps bans ordered and unique without another request", async () => {
  const key = projectKeys.bans("project");
  const ban = { actor_id: "actor", id: "b" };
  const other = { actor_id: "other", id: "a" };
  client.setQueryData(key, [other]);
  api.banProjectUser.mockResolvedValue({ status: 201, data: ban });
  const refresh = vi.spyOn(client, "invalidateQueries");
  await banProjectActor("project", "actor", "reason");
  await banProjectActor("project", "actor", "reason");
  expect(client.getQueryData(key)).toEqual([ban, other]);
  await unbanProjectActor("project", "actor");
  expect(client.getQueryData(key)).toEqual([other]);
  expect(refresh).not.toHaveBeenCalled();
});
