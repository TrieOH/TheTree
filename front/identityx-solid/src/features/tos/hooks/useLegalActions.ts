import { Effect } from "effect";
import { createSignal } from "solid-js";
import { toast } from "@trieoh/ui-solid";
import type {
  LegalChange,
  LegalDocument,
  LegalDraft,
} from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";
import { refreshVerification } from "@/features/projects/api/cache";
import { legalKeys, type ProjectLegalKind } from "../api/query-keys";
import {
  deleteDraftEffect,
  exportAcceptancesEffect,
  inspectVersionEffect,
  publishLegalEffect,
  saveDraftEffect,
  scheduleDraftEffect,
  sendTestEmailEffect,
  unscheduleDraftEffect,
  withdrawLegalEffect,
  type LegalActionError,
} from "../api/effects";

interface Editor {
  projectId: () => string;
  kind: () => ProjectLegalKind;
  draft: () => LegalDraft | undefined | null;
  change: () => LegalChange | "";
  summary: () => string;
  content: () => string;
  effectiveAt: () => string;
  publishOn: () => string;
  userCount: () => number;
  clear: () => void;
}

function invalidateDocument(projectId: string, kind: ProjectLegalKind) {
  const keys = [
    legalKeys.document(projectId, kind),
    legalKeys.versions(projectId, kind),
    legalKeys.draft(projectId, kind),
    legalKeys.stats(projectId, kind),
    legalKeys.acceptances(projectId, kind),
  ];
  return Promise.all([
    ...keys.map((queryKey) =>
      appQueryClient.invalidateQueries({ queryKey, exact: true }),
    ),
    refreshVerification(appQueryClient, projectId),
  ]);
}

export function useLegalActions(editor: Editor) {
  const { projectId, kind } = editor;
  const [busy, setBusy] = createSignal<string | null>(null);
  const [selectedVersion, setSelectedVersion] =
    createSignal<LegalDocument | null>(null);
  const [confirmed, setConfirmed] = createSignal<number | null>(null);
  const [mismatchWarning, setMismatchWarning] = createSignal<number | null>(
    null,
  );
  const activeUsers = () => confirmed() ?? editor.userCount();

  function resetDocument() {
    setSelectedVersion(null);
    setConfirmed(null);
    setMismatchWarning(null);
  }

  function reportFailure(
    action: string,
    failure: LegalActionError,
    confirmsCount: boolean,
  ) {
    const count = failure.affectedUsersMismatch;
    if (!confirmsCount || count === undefined) {
      toast.error(failure.message);
      return;
    }
    setConfirmed(count);
    setMismatchWarning(count);
    const next =
      action === "publish"
        ? "Confirm and publish again."
        : "Review and confirm again.";
    toast.error(`Active users changed to ${count}. ${next}`);
  }

  async function run<A>(
    action: string,
    task: Effect.Effect<A, LegalActionError>,
    success: (value: A) => void,
    refresh: "draft" | "document" | "none" = "draft",
  ) {
    if (busy() !== null) return;
    const id = projectId();
    const document = kind();
    const current = () => id === projectId() && document === kind();
    const confirmsCount = action === "schedule" || action === "publish";
    setBusy(action);
    if (confirmsCount) setMismatchWarning(null);
    try {
      const result = await Effect.runPromise(Effect.result(task));
      if (result._tag === "Failure") {
        if (current()) reportFailure(action, result.failure, confirmsCount);
        return;
      }
      if (current()) success(result.success);
      if (refresh === "draft") {
        await appQueryClient.invalidateQueries({
          queryKey: legalKeys.draft(id, document),
          exact: true,
        });
      } else if (refresh === "document") {
        await invalidateDocument(id, document);
      }
    } finally {
      setBusy(null);
    }
  }

  function fields(publishing: boolean) {
    const change = editor.change();
    const summary = editor.summary().trim();
    const content = editor.content().trim();
    if (!change) {
      toast.error(
        "Choose whether this change is a major update or a revision.",
      );
      return;
    }
    if (publishing && !summary) {
      toast.error("Enter a short summary of what changed.");
      return;
    }
    if (!content) {
      toast.error("Enter the document content in Markdown.");
      return;
    }
    const date = editor.effectiveAt();
    return {
      change,
      summary,
      content,
      effective_at:
        change === "major" && date
          ? new Date(`${date}T00:00:00Z`).toISOString()
          : undefined,
    };
  }

  function handleSaveDraft() {
    const body = fields(false);
    if (!body) return;
    return run(
      "draft",
      saveDraftEffect(projectId(), kind(), {
        ...body,
        summary: body.summary || undefined,
      }),
      () => toast.success("Draft saved."),
    );
  }

  function handlePublish(e: SubmitEvent) {
    e.preventDefault();
    const body = fields(true);
    if (!body) return;
    return run(
      "publish",
      publishLegalEffect(projectId(), kind(), {
        ...body,
        affected_users: body.change === "major" ? activeUsers() : undefined,
      }),
      (res) => {
        if (res.status !== 200) return;
        editor.clear();
        setConfirmed(null);
        toast.success(`Published v${res.data.version}.`);
      },
      "document",
    );
  }

  function handleSchedule() {
    const draft = editor.draft();
    const date = editor.publishOn();
    if (!draft) return toast.error("Save a draft before scheduling.");
    if (!date) return toast.error("Pick a date to publish on.");
    return run(
      "schedule",
      scheduleDraftEffect(projectId(), kind(), {
        publish_on: date,
        hash: draft.hash,
        affected_users: draft.change === "major" ? activeUsers() : undefined,
      }),
      () => toast.success(`Scheduled for ${date}.`),
    );
  }

  return {
    activeUsers,
    busy,
    mismatchWarning,
    selectedVersion,
    setSelectedVersion,
    resetDocument,
    handleSaveDraft,
    handlePublish,
    handleSchedule,
    handleDeleteDraft: () =>
      run("delete-draft", deleteDraftEffect(projectId(), kind()), () => {
        editor.clear();
        toast.success("Draft deleted.");
      }),
    handleSendTestEmail: () =>
      run(
        "test-email",
        sendTestEmailEffect(projectId(), kind()),
        () => toast.success("Test email sent to your address."),
        "none",
      ),
    handleUnschedule: () =>
      run("unschedule", unscheduleDraftEffect(projectId(), kind()), () =>
        toast.success("Schedule cancelled."),
      ),
    handleWithdraw: (version: string) =>
      run(
        `withdraw:${version}`,
        withdrawLegalEffect(projectId(), kind(), version),
        () => toast.success(`Withdrew v${version}.`),
        "document",
      ),
    handleInspectVersion: (version: string) =>
      run(
        `view:${version}`,
        inspectVersionEffect(projectId(), kind(), version),
        (res) => {
          if (res.status === 200) setSelectedVersion(res.data);
        },
        "none",
      ),
    handleExportCsv: () =>
      run(
        "export",
        exportAcceptancesEffect(projectId(), kind()),
        (res) => downloadCsv(kind(), res.data),
        "none",
      ),
  };
}

function downloadCsv(kind: ProjectLegalKind, data: unknown) {
  const text = typeof data === "string" ? data : JSON.stringify(data, null, 2);
  const url = URL.createObjectURL(
    new Blob([text], { type: "text/csv;charset=utf-8" }),
  );
  try {
    const link = document.createElement("a");
    link.href = url;
    link.download = `${kind}-acceptances.csv`;
    link.click();
  } finally {
    URL.revokeObjectURL(url);
  }
}
