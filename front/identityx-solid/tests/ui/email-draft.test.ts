import { flush } from "solid-js";
import { afterEach, expect, it, vi } from "vitest";
import type { EffectiveEmailTemplate } from "@trieoh/identityx-api/schemas";
import { useEmailDraft } from "@/features/emails/hooks/useEmailDraft";
import { emailKeys } from "@/features/emails/api";
import { appQueryClient } from "@/shared/lib/query-client";

const put = vi.hoisted(() => vi.fn());
vi.mock("@trieoh/identityx-api", () => ({ putEmailTemplate: put }));
vi.mock("@trieoh/ui-solid", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const template: EffectiveEmailTemplate = {
  kind: "verify", subject: "Welcome", body: "{{.ActionURL}}", source: "default",
};

afterEach(() => {
  appQueryClient.clear();
  put.mockReset();
});

it("keeps a late response in the original project and preserves newer edits", async () => {
  let id = "a";
  const draft = useEmailDraft(() => id, () => template);
  const pending = Promise.withResolvers<unknown>();
  put.mockReturnValueOnce(pending.promise);
  for (const key of ["a", "b"]) appQueryClient.setQueryData(emailKeys.project(key), [template]);
  draft.patch({ subject: "First" });
  flush();
  const saving = draft.save();
  draft.patch({ subject: "Newer" });
  flush();
  id = "b";
  const saved = { ...template, subject: "First", source: "override" };
  pending.resolve({ status: 200, data: saved });
  await saving;
  flush();
  expect(appQueryClient.getQueryData(emailKeys.project("a"))).toEqual([saved]);
  expect(appQueryClient.getQueryData(emailKeys.project("b"))).toEqual([template]);
  expect(draft.subject()).toBe("Newer");
});

it("keeps validation and discard local to the selected template", async () => {
  let current = template;
  const draft = useEmailDraft(() => "a", () => current);
  draft.patch({ subject: " " });
  flush();
  await draft.save();
  flush();
  expect(draft.errors().subject).toBeTruthy();
  current = { ...template, kind: "reset" };
  expect(draft.errors().subject).toBeUndefined();
  draft.patch({ body: "No link" });
  flush();
  await draft.save();
  flush();
  expect(put).not.toHaveBeenCalled();
  draft.discard();
  flush();
  expect(draft.dirty()).toBe(false);
  current = template;
  expect(draft.subject()).toBe(" ");
});
