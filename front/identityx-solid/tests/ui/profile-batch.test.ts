import { expect, it, vi } from "vitest";
import { profileKeys } from "@/features/profiles/api/query-keys";
import { actorProfilesQueryOptions, projectProfilesBatchQueryOptions } from "@/features/profiles/api/batch";

const { platform, project } = vi.hoisted(() => ({ platform: vi.fn(), project: vi.fn() }));
vi.mock("@trieoh/identityx-api", () => ({
  batchGetPlatformProfiles: platform,
  batchGetProjectProfiles: project,
}));

it("keeps platform profiles separate from project profiles with overlapping IDs", () => {
  const scoped = projectProfilesBatchQueryOptions("z", ["a", "a"]);
  const platform = actorProfilesQueryOptions(["a", "z"]);
  expect(scoped.queryKey).not.toEqual(platform.queryKey);
  for (const key of [scoped.queryKey, platform.queryKey]) {
    expect(key.slice(0, profileKeys.batches().length)).toEqual(profileKeys.batches());
  }
  expect(scoped.queryKey).toEqual(projectProfilesBatchQueryOptions("z", ["a"]).queryKey);
  expect(scoped.queryKey).not.toEqual(projectProfilesBatchQueryOptions("y", ["a"]).queryKey);
});

it("deduplicates IDs before splitting a project lookup into batches of 200", async () => {
  const ids = Array.from({ length: 201 }, (_, i) => String(i).padStart(3, "0"));
  project.mockImplementation(async (_, body) => ({
    status: 200, data: { items: body.actor_ids.map((actor_id: string) => ({ actor_id })) },
  }));
  const query = projectProfilesBatchQueryOptions("p", ["", ...ids, ...ids]);
  const signal = new AbortController().signal;
  expect(Object.keys(await query.queryFn({ signal }))).toHaveLength(201);
  expect(project).toHaveBeenCalledTimes(2);
  expect(project).toHaveBeenLastCalledWith("p", { actor_ids: ["200"] }, { signal });
  expect(platform).not.toHaveBeenCalled();
});
