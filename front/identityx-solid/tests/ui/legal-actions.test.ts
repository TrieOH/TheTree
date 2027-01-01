import { beforeEach, expect, it, vi } from "vitest";
import { useLegalActions } from "@/features/tos/hooks/useLegalActions";
import { legalKeys, type ProjectLegalKind } from "@/features/tos/api/query-keys";
import { projectKeys } from "@/features/projects/api/query-keys";

const { publish, saveDraft, invalidate } = vi.hoisted(() => ({
  publish: vi.fn(),
  saveDraft: vi.fn(),
  invalidate: vi.fn(),
}));
vi.mock("@trieoh/identityx-api", () => ({
  publishProjectLegalDocument: publish,
  saveProjectLegalDraft: saveDraft,
}));
vi.mock("@trieoh/ui-solid", () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}));
vi.mock("@/shared/lib/query-client", () => ({
  appQueryClient: { invalidateQueries: invalidate },
}));
beforeEach(() => vi.clearAllMocks());

function setup() {
  let kind: ProjectLegalKind = "terms";
  const clear = vi.fn();
  const actions = useLegalActions({
    projectId: () => "p",
    kind: () => kind,
    draft: () => undefined,
    change: () => "major",
    summary: () => " updated ",
    content: () => " body ",
    effectiveAt: () => "2026-05-01",
    publishOn: () => "",
    userCount: () => 7,
    clear,
  });
  return {
    actions,
    clear,
    submit: () => actions.handlePublish(new SubmitEvent("submit")),
    switchTab() {
      kind = "privacy_policy";
      actions.resetDocument();
    },
  };
}

it("requires confirmation again after a conflict, including a new count of zero", async () => {
  const { actions, submit, clear } = setup();
  publish.mockRejectedValueOnce({
    envelope: { code: 409, data: { active_users: 0 } },
  });
  await submit();
  expect(actions.busy()).toBeNull();
  expect(actions.mismatchWarning()).toBe(0);
  expect(clear).not.toHaveBeenCalled();
  expect(invalidate).not.toHaveBeenCalled();
  publish.mockResolvedValueOnce({ status: 200, data: { version: "2" } });
  await submit();
  expect(publish).toHaveBeenLastCalledWith("p", "terms", {
    change: "major",
    summary: "updated",
    content: "body",
    effective_at: "2026-05-01T00:00:00.000Z",
    affected_users: 0,
  });
  expect(clear).toHaveBeenCalledOnce();
  expect(actions.mismatchWarning()).toBeNull();
});

it("invalidates the original document without clearing edits on another tab", async () => {
  const { submit, switchTab, clear } = setup();
  publish.mockResolvedValueOnce({ status: 200, data: { version: "2" } });
  const pending = submit();
  switchTab();
  await pending;
  expect(clear).not.toHaveBeenCalled();
  expect(invalidate).toHaveBeenCalledWith({
    queryKey: legalKeys.document("p", "terms"),
    exact: true,
  });
  expect(invalidate).toHaveBeenCalledWith({
    queryKey: legalKeys.versions("p", "terms"),
    exact: true,
  });
  expect(invalidate).toHaveBeenCalledWith({
    queryKey: legalKeys.draft("p", "terms"),
    exact: true,
  });
  expect(invalidate).toHaveBeenCalledWith({
    queryKey: projectKeys.verification("p"),
    exact: true,
  });
});

it("refreshes only the draft when saving unpublished changes", async () => {
  saveDraft.mockResolvedValueOnce({ status: 200 });
  await setup().actions.handleSaveDraft();
  expect(invalidate).toHaveBeenCalledExactlyOnceWith({
    queryKey: legalKeys.draft("p", "terms"),
    exact: true,
  });
});
