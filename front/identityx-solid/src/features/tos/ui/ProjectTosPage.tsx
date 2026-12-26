import type { JSX } from "@solidjs/web";
import { useQuery } from "@trieoh/front-core-solid";
import {
  deleteProjectLegalDraft,
  exportProjectLegalAcceptances,
  getProjectLegalDocumentVersion,
  publishProjectLegalDocument,
  saveProjectLegalDraft,
  scheduleProjectLegalDraft,
  sendProjectLegalTestEmail,
  unscheduleProjectLegalDraft,
  withdrawProjectLegalDocument,
} from "@trieoh/identityx-api";
import type {
  LegalAcceptanceSource,
  LegalChange,
  LegalDocument,
  LegalDocumentVersion,
} from "@trieoh/identityx-api/schemas";
import {
  Avatar,
  Badge,
  Button,
  CopyButton,
  EmptyState,
  InputLabel,
  Markdown,
  Skeleton,
  Tabs,
  Textarea,
  cn,
  toast,
} from "@trieoh/ui-solid";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { LoadError } from "@/features/admin/shell/LoadError";
import { SectionTabs } from "@/features/admin/shell/SectionTabs";
import { For, Show, createSignal } from "solid-js";
import Calendar from "~icons/lucide/calendar";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import Download from "~icons/lucide/download";
import Eye from "~icons/lucide/eye";
import FileText from "~icons/lucide/file-text";
import History from "~icons/lucide/history";
import Mail from "~icons/lucide/mail";
import Pencil from "~icons/lucide/pencil";
import Save from "~icons/lucide/save";
import Send from "~icons/lucide/send";
import Shield from "~icons/lucide/shield";
import Trash2 from "~icons/lucide/trash-2";
import TriangleAlert from "~icons/lucide/triangle-alert";
import Undo2 from "~icons/lucide/undo-2";
import Users from "~icons/lucide/users";
import { httpMessage, httpStatus } from "@/features/admin/shell/errors";
import { formatTimestamp } from "@/features/domains/model";
import { appQueryClient } from "@/shared/lib/query-client";
import {
  legalKeys,
  projectLegalAcceptancesQueryOptions,
  projectLegalDocumentQueryOptions,
  projectLegalDraftQueryOptions,
  projectLegalStatsQueryOptions,
  projectLegalVersionsQueryOptions,
  type ProjectLegalKind,
} from "../api";

const DEFAULT_MARKDOWN: Record<ProjectLegalKind, string> = {
  terms: `# Terms of Service

By accessing or using this service, you agree to be bound by these Terms of Service.

## 1. Accounts & Security
You are responsible for maintaining the confidentiality of your account credentials and for all activity under your account.

## 2. Changes to Terms
We may update these terms from time to time. Existing users will be notified at least 30 days before major changes take effect.`,
  privacy_policy: `# Privacy Policy

This Privacy Policy explains how we collect, use, and protect your personal data in accordance with applicable data protection laws (including LGPD).

## 1. Data We Collect
We collect only the information necessary to provide and secure your account.

## 2. Your Rights
You may request a copy of your data or close your account at any time in your account settings.`,
};

const ACCEPTANCE_SOURCES: Record<LegalAcceptanceSource, string> = {
  sign_up: "Sign-up",
  set_password: "Password setup",
  signed_in: "Signed in",
  project_creation: "Project creation",
  ownership_transfer: "Ownership transfer",
};

const acceptanceColumns =
  "sm:grid-cols-[minmax(0,1.4fr)_5rem_minmax(0,9rem)_10rem] sm:items-center sm:gap-4";

type SubTab = "editor" | "versions" | "acceptances";

function extractAffectedUsersMismatch(err: unknown): number | null {
  if (!err || typeof err !== "object") return null;
  const candidate = err as {
    data?: { active_users?: number; affected_users?: number; type?: string };
    active_users?: number;
    affected_users?: number;
    type?: string;
  };
  const payload = candidate.data ?? candidate;
  const isMismatch =
    typeof payload.type === "string" &&
    payload.type.includes("legal-affected-users-mismatch");
  if (!isMismatch && httpStatus(err) !== 409) return null;
  const count = payload.active_users ?? payload.affected_users;
  return typeof count === "number" ? count : null;
}

function isWithdrawable(version: LegalDocumentVersion): boolean {
  if (version.change !== "major" || version.withdrawn_at) return false;
  return new Date(version.effective_at).getTime() > Date.now();
}

export function ProjectTosPage(props: { projectId: string }) {
  const [kind, setKind] = createSignal<ProjectLegalKind>("terms");
  const [subTab, setSubTab] = createSignal<SubTab>("editor");
  const [viewMode, setViewMode] = createSignal<"edit" | "preview">("edit");

  const docQuery = useQuery(() =>
    projectLegalDocumentQueryOptions(props.projectId, kind()),
  );
  const draftQuery = useQuery(() =>
    projectLegalDraftQueryOptions(props.projectId, kind()),
  );
  const versionsQuery = useQuery(() =>
    projectLegalVersionsQueryOptions(props.projectId, kind()),
  );
  const statsQuery = useQuery(() =>
    projectLegalStatsQueryOptions(props.projectId, kind()),
  );
  const acceptancesQuery = useQuery(() => ({
    ...projectLegalAcceptancesQueryOptions(props.projectId, kind()),
    enabled: subTab() === "acceptances",
  }));

  // Local editor state keyed by `${projectId}:${kind}` so switching tabs resets cleanly
  const [edits, setEdits] = createSignal<{
    scope: string;
    content?: string;
    summary?: string;
    change?: LegalChange | "";
    effectiveAt?: string;
    publishOn?: string;
  }>({ scope: "" });

  const [confirmedActiveUsers, setConfirmedActiveUsers] = createSignal<
    number | null
  >(null);
  const [mismatchWarning, setMismatchWarning] = createSignal<number | null>(
    null,
  );
  const [busy, setBusy] = createSignal<string | null>(null);
  const [selectedVersion, setSelectedVersion] =
    createSignal<LegalDocument | null>(null);

  const scopeKey = () => `${props.projectId}:${kind()}`;
  const currentEdit = () =>
    edits().scope === scopeKey() ? edits() : { scope: scopeKey() };

  const patchEdit = (
    patch: Partial<{
      content: string;
      summary: string;
      change: LegalChange | "";
      effectiveAt: string;
      publishOn: string;
    }>,
  ) => {
    setEdits({ ...currentEdit(), ...patch, scope: scopeKey() });
  };

  const content = () =>
    currentEdit().content ??
    draftQuery().data?.content ??
    docQuery().data?.content ??
    DEFAULT_MARKDOWN[kind()];

  const summary = () =>
    currentEdit().summary ?? draftQuery().data?.summary ?? "";

  // Never preselect change for publishing
  const change = (): LegalChange | "" => currentEdit().change ?? "";

  const effectiveAt = () =>
    currentEdit().effectiveAt ??
    (draftQuery().data?.effective_at
      ? draftQuery().data!.effective_at!.slice(0, 10)
      : "");

  const publishOn = () =>
    currentEdit().publishOn ?? draftQuery().data?.publish_on ?? "";

  const activeUsers = () =>
    confirmedActiveUsers() ?? statsQuery().data?.active_users ?? 0;

  async function invalidateAll() {
    const k = kind();
    await Promise.all([
      appQueryClient.invalidateQueries({
        queryKey: legalKeys.document(props.projectId, k),
      }),
      appQueryClient.invalidateQueries({
        queryKey: legalKeys.draft(props.projectId, k),
      }),
      appQueryClient.invalidateQueries({
        queryKey: legalKeys.versions(props.projectId, k),
      }),
      appQueryClient.invalidateQueries({
        queryKey: legalKeys.stats(props.projectId, k),
      }),
      appQueryClient.invalidateQueries({
        queryKey: legalKeys.acceptances(props.projectId, k),
      }),
    ]);
  }

  async function handleSaveDraft() {
    const selectedChange = change();
    if (!selectedChange) {
      toast.error("Choose whether this change is a major update or a revision.");
      return;
    }
    if (!content().trim()) {
      toast.error("Enter the document content in Markdown.");
      return;
    }
    setBusy("draft");
    try {
      const res = await saveProjectLegalDraft(props.projectId, kind(), {
        change: selectedChange,
        summary: summary().trim() || undefined,
        content: content().trim(),
        effective_at:
          selectedChange === "major" && effectiveAt()
            ? new Date(`${effectiveAt()}T00:00:00Z`).toISOString()
            : undefined,
      });
      if (res.status === 200) {
        await invalidateAll();
        toast.success("Draft saved.");
      }
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to save draft.");
    } finally {
      setBusy(null);
    }
  }

  async function handleDeleteDraft() {
    setBusy("delete-draft");
    try {
      await deleteProjectLegalDraft(props.projectId, kind());
      setEdits({ scope: "" });
      await invalidateAll();
      toast.success("Draft deleted.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to delete draft.");
    } finally {
      setBusy(null);
    }
  }

  async function handleSendTestEmail() {
    setBusy("test-email");
    try {
      await sendProjectLegalTestEmail(props.projectId, kind());
      toast.success("Test email sent to your address.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to send test email.");
    } finally {
      setBusy(null);
    }
  }

  async function handleSchedule() {
    const draft = draftQuery().data;
    if (!draft) {
      toast.error("Save a draft before scheduling.");
      return;
    }
    if (!publishOn()) {
      toast.error("Pick a date to publish on.");
      return;
    }
    setBusy("schedule");
    setMismatchWarning(null);
    try {
      await scheduleProjectLegalDraft(props.projectId, kind(), {
        publish_on: publishOn(),
        hash: draft.hash,
        affected_users: draft.change === "major" ? activeUsers() : undefined,
      });
      await invalidateAll();
      toast.success(`Scheduled for ${publishOn()}.`);
    } catch (err) {
      const updatedCount = extractAffectedUsersMismatch(err);
      if (updatedCount !== null) {
        setConfirmedActiveUsers(updatedCount);
        setMismatchWarning(updatedCount);
        toast.error(
          `Active users changed to ${updatedCount}. Review and confirm again.`,
        );
      } else {
        toast.error(httpMessage(err) ?? "Failed to schedule draft.");
      }
    } finally {
      setBusy(null);
    }
  }

  async function handleUnschedule() {
    setBusy("unschedule");
    try {
      await unscheduleProjectLegalDraft(props.projectId, kind());
      await invalidateAll();
      toast.success("Schedule cancelled.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to cancel schedule.");
    } finally {
      setBusy(null);
    }
  }

  async function handlePublish(e: SubmitEvent) {
    e.preventDefault();
    const selectedChange = change();
    if (!selectedChange) {
      toast.error("Choose whether this change is a major update or a revision.");
      return;
    }
    if (!summary().trim()) {
      toast.error("Enter a short summary of what changed.");
      return;
    }
    if (!content().trim()) {
      toast.error("Enter the document content in Markdown.");
      return;
    }
    setBusy("publish");
    setMismatchWarning(null);
    try {
      const res = await publishProjectLegalDocument(props.projectId, kind(), {
        change: selectedChange,
        summary: summary().trim(),
        content: content().trim(),
        effective_at:
          selectedChange === "major" && effectiveAt()
            ? new Date(`${effectiveAt()}T00:00:00Z`).toISOString()
            : undefined,
        affected_users: selectedChange === "major" ? activeUsers() : undefined,
      });
      if (res.status === 200) {
        setEdits({ scope: "" });
        setConfirmedActiveUsers(null);
        await invalidateAll();
        toast.success(`Published v${res.data.version}.`);
      }
    } catch (err) {
      const updatedCount = extractAffectedUsersMismatch(err);
      if (updatedCount !== null) {
        setConfirmedActiveUsers(updatedCount);
        setMismatchWarning(updatedCount);
        toast.error(
          `Active users changed to ${updatedCount}. Confirm and publish again.`,
        );
      } else {
        toast.error(httpMessage(err) ?? "Failed to publish document.");
      }
    } finally {
      setBusy(null);
    }
  }

  async function handleWithdraw(version: string) {
    setBusy(`withdraw:${version}`);
    try {
      await withdrawProjectLegalDocument(props.projectId, kind(), version);
      await invalidateAll();
      toast.success(`Withdrew v${version}.`);
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to withdraw version.");
    } finally {
      setBusy(null);
    }
  }

  async function handleInspectVersion(version: string) {
    setBusy(`view:${version}`);
    try {
      const res = await getProjectLegalDocumentVersion(
        props.projectId,
        kind(),
        version,
      );
      if (res.status === 200) setSelectedVersion(res.data);
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to load version.");
    } finally {
      setBusy(null);
    }
  }

  async function handleExportCsv() {
    setBusy("export");
    try {
      const res = await exportProjectLegalAcceptances(props.projectId, kind());
      const csvText =
        typeof res.data === "string"
          ? res.data
          : JSON.stringify(res.data, null, 2);
      const blob = new Blob([csvText], { type: "text/csv;charset=utf-8" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `${kind()}-acceptances.csv`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to export acceptances.");
    } finally {
      setBusy(null);
    }
  }

  return (
    <div class="flex flex-col gap-5">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div class="flex items-center gap-2">
            <h1 class="font-heading text-xl font-semibold tracking-tight">
              Legal documents
            </h1>
            <Show when={!docQuery().isPending}>
              <Show
                when={docQuery().data}
                fallback={<Badge variant="muted">Not published</Badge>}
              >
                {(doc) => <Badge variant="success">v{doc().version}</Badge>}
              </Show>
            </Show>
          </div>
          <p class="mt-0.5 text-xs text-muted-foreground">
            Write, version, and publish your project&apos;s terms of service and
            privacy policy.
          </p>
        </div>

        <SectionTabs<ProjectLegalKind>
          ariaLabel="Document"
          value={kind()}
          onChange={(next) => {
            setKind(next);
            setSelectedVersion(null);
            setMismatchWarning(null);
          }}
          items={[
            { id: "terms", label: "Terms of service", icon: FileText },
            { id: "privacy_policy", label: "Privacy policy", icon: Shield },
          ]}
        />
      </div>

      <Tabs<SubTab>
        variant="underline"
        size="sm"
        ariaLabel="Document sections"
        value={subTab()}
        onChange={setSubTab}
        listClass="[&>button]:min-h-10 [&>button]:px-3"
        items={[
          { id: "editor", label: "Editor", icon: Pencil },
          {
            id: "versions",
            label: "Versions",
            icon: History,
            count: versionsQuery().data?.length,
          },
          { id: "acceptances", label: "Acceptances", icon: Users },
        ]}
      />

      <Show when={subTab() === "editor"}>
        <form onSubmit={handlePublish} class="flex flex-col gap-5">
          <Show when={draftQuery().data}>
            {(draft) => (
              <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-card px-4 py-3 text-xs sm:px-5">
                <div class="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1 text-muted-foreground">
                  <Badge variant="warning">
                    {draft().publish_on ? "Scheduled" : "Draft"}
                  </Badge>
                  <Show when={draft().publish_on}>
                    {(day) => (
                      <span>
                        Publishes on{" "}
                        <strong class="font-medium text-foreground tabular-nums">
                          {day()}
                        </strong>
                      </span>
                    )}
                  </Show>
                  <span>Saved {formatTimestamp(draft().updated_at)}</span>
                </div>
                <div class="flex flex-wrap items-center gap-1.5">
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    class="text-xs"
                    disabled={busy() !== null}
                    onClick={() => void handleSendTestEmail()}
                  >
                    <Mail class="size-3.5" aria-hidden="true" />
                    Send test email
                  </Button>
                  <Show when={draft().publish_on}>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      class="text-xs"
                      disabled={busy() !== null}
                      onClick={() => void handleUnschedule()}
                    >
                      Cancel schedule
                    </Button>
                  </Show>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    aria-label="Delete draft"
                    title="Delete draft"
                    class="px-2.5 text-destructive hover:text-destructive"
                    disabled={busy() !== null}
                    onClick={() => void handleDeleteDraft()}
                  >
                    <Trash2 class="size-3.5" aria-hidden="true" />
                  </Button>
                </div>
              </div>
            )}
          </Show>

          <div class="overflow-hidden rounded-xl border border-border bg-card focus-within:border-accent/50">
            <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-background/30 px-4 py-2 sm:px-5">
              <div class="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                <Show
                  when={docQuery().data}
                  fallback={
                    <span class="font-medium text-foreground">
                      New document (Markdown)
                    </span>
                  }
                >
                  {(doc) => (
                    <>
                      <span class="inline-flex items-center gap-1.5 font-medium text-foreground">
                        <CheckCircle2
                          class="size-3.5 text-success"
                          aria-hidden="true"
                        />
                        v{doc().version} live
                      </span>
                      <span>Effective {formatTimestamp(doc().effective_at)}</span>
                    </>
                  )}
                </Show>
              </div>
              <SectionTabs<"edit" | "preview">
                ariaLabel="Editor mode"
                value={viewMode()}
                onChange={setViewMode}
                items={[
                  { id: "edit", label: "Edit", icon: Pencil },
                  { id: "preview", label: "Preview", icon: Eye },
                ]}
              />
            </div>

            <Show
              when={viewMode() === "edit"}
              fallback={
                <div class="h-105 overflow-y-auto p-5 sm:p-6">
                  <Markdown
                    source={content()}
                    class="mx-auto max-w-[72ch]"
                  />
                </div>
              }
            >
              <Textarea
                aria-label="Document in Markdown"
                value={content()}
                onInput={(e) => patchEdit({ content: e.currentTarget.value })}
                placeholder="# Terms of Service…"
                class="block h-105 rounded-none border-0 bg-transparent p-4 font-mono text-[13px] leading-relaxed shadow-none focus-visible:ring-0 focus-visible:ring-offset-0 sm:p-5"
              />
            </Show>
          </div>

          <div class="overflow-hidden rounded-xl border border-border bg-card text-sm">
            <div class="border-b border-border px-4 py-4 sm:px-5">
              <h2 class="font-heading text-sm font-semibold tracking-tight">
                Release
              </h2>
              <p class="mt-0.5 text-xs text-muted-foreground">
                Choose how this version reaches the people who already have an
                account.
              </p>
            </div>

            <div class="space-y-4 p-4 sm:p-5">
              <fieldset>
                <legend class="sr-only">Change type</legend>
                <div class="grid gap-3 sm:grid-cols-2">
                  <ChangeOption
                    value="revision"
                    selected={change() === "revision"}
                    onSelect={() => patchEdit({ change: "revision" })}
                    title="Revision"
                    description="Fixes wording. Applies right away and notifies nobody. Admins can publish it."
                  />
                  <ChangeOption
                    value="major"
                    selected={change() === "major"}
                    onSelect={() => patchEdit({ change: "major" })}
                    title="Major update"
                    description={
                      <>
                        Emails{" "}
                        <strong class="font-medium text-foreground tabular-nums">
                          {activeUsers()} active users
                        </strong>
                        , who accept again. Takes effect in 30 days or more.
                        Owner only.
                      </>
                    }
                  />
                </div>
              </fieldset>

              <InputLabel
                {...accessInput}
                name="summary"
                label="Summary of changes"
                value={summary()}
                onInput={(e) => patchEdit({ summary: e.currentTarget.value })}
                placeholder="One or two sentences describing what changed…"
                maxlength={1000}
              />

              <Show when={change() === "major"}>
                <div class="grid items-start gap-4 sm:grid-cols-2">
                  <InputLabel
                    {...accessInput}
                    type="date"
                    name="effective_at"
                    label="Effective date (optional)"
                    hint="At least 30 days from publishing."
                    value={effectiveAt()}
                    onInput={(e) =>
                      patchEdit({ effectiveAt: e.currentTarget.value })
                    }
                  />
                  <div class="flex items-start gap-2">
                    <div class="min-w-0 flex-1">
                      <InputLabel
                        {...accessInput}
                        type="date"
                        name="publish_on"
                        label="Publish on (optional)"
                        hint={
                          draftQuery().data
                            ? "Schedules the saved draft."
                            : "Save a draft to schedule it."
                        }
                        value={publishOn()}
                        onInput={(e) =>
                          patchEdit({ publishOn: e.currentTarget.value })
                        }
                      />
                    </div>
                    <Button
                      type="button"
                      variant="outline"
                      class="h-13"
                      disabled={busy() !== null || !draftQuery().data}
                      onClick={() => void handleSchedule()}
                    >
                      <Calendar class="size-3.5" aria-hidden="true" />
                      Schedule
                    </Button>
                  </div>
                </div>
              </Show>

              <Show when={mismatchWarning() !== null}>
                <div
                  role="alert"
                  class="flex items-start gap-2.5 rounded-xl border border-warning/40 bg-warning/10 px-3.5 py-3 text-xs"
                >
                  <TriangleAlert
                    class="mt-0.5 size-4 shrink-0 text-warning"
                    aria-hidden="true"
                  />
                  <p>
                    The number of active users changed to{" "}
                    <strong class="tabular-nums">{mismatchWarning()}</strong>.
                    Review it and submit again to continue.
                  </p>
                </div>
              </Show>
            </div>

            <div class="flex flex-wrap items-center justify-between gap-3 border-t border-border bg-background/30 px-4 py-3 sm:px-5">
              <p class="text-xs text-muted-foreground">
                {change()
                  ? "Publishing makes this version public."
                  : "Choose a change type to save or publish."}
              </p>
              <div class="flex items-center gap-2 max-sm:w-full max-sm:[&>button]:flex-1">
                <Button
                  type="button"
                  variant="outline"
                  disabled={busy() !== null}
                  onClick={() => void handleSaveDraft()}
                >
                  <Save class="size-3.5" aria-hidden="true" />
                  {busy() === "draft" ? "Saving…" : "Save draft"}
                </Button>
                <Button type="submit" disabled={busy() !== null || !change()}>
                  <Send class="size-3.5" aria-hidden="true" />
                  {busy() === "publish" ? "Publishing…" : "Publish"}
                </Button>
              </div>
            </div>
          </div>
        </form>
      </Show>

      <Show when={subTab() === "versions"}>
        <div class="flex flex-col gap-5">
          <div class="overflow-hidden rounded-xl border border-border bg-card">
            <Show
              when={!versionsQuery().isPending}
              fallback={<ListSkeleton />}
            >
              <Show
                when={(versionsQuery().data?.length ?? 0) > 0}
                fallback={
                  <Show
                    when={versionsQuery().isError}
                    fallback={
                      <EmptyState
                        variant="plain"
                        glow={false}
                        class="[&_h3]:font-heading [&_h3]:text-sm [&_p]:text-xs"
                        title="No published versions yet"
                        description="Publish the first one from the Editor tab."
                      />
                    }
                  >
                    <LoadError
                      variant="plain"
                      what="published versions"
                      error={versionsQuery().error}
                      onRetry={() => void versionsQuery().refetch()}
                    />
                  </Show>
                }
              >
                <ul class="divide-y divide-border">
                  <For each={versionsQuery().data ?? []}>
                    {(ver) => (
                      <li
                        class={cn(
                          "grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 px-4 py-3.5 sm:px-5",
                          selectedVersion()?.version === ver.version &&
                            "bg-accent/5",
                        )}
                      >
                        <div class="flex flex-wrap items-center gap-2">
                          <span class="font-mono text-sm font-semibold text-foreground">
                            v{ver.version}
                          </span>
                          <Badge
                            variant={
                              ver.change === "major" ? "outline" : "muted"
                            }
                            class="capitalize"
                          >
                            {ver.change}
                          </Badge>
                          <Show when={ver.version === docQuery().data?.version}>
                            <Badge variant="success">Live</Badge>
                          </Show>
                          <Show when={ver.withdrawn_at}>
                            <Badge
                              variant="destructive"
                              class="dark:text-destructive"
                            >
                              Withdrawn
                            </Badge>
                          </Show>
                        </div>
                        {/* On a phone the buttons share only the first line, and the text gets the full width. */}
                        <div class="row-start-2 space-y-1 max-sm:col-span-2">
                          <p class="text-[13px] text-foreground">
                            {ver.summary}
                          </p>
                          <p class="flex flex-wrap gap-x-1.5 text-xs text-muted-foreground">
                            <span>
                              Published {formatTimestamp(ver.published_at)}
                            </span>
                            <span aria-hidden="true" class="max-sm:hidden">
                              ·
                            </span>
                            <span>
                              Effective {formatTimestamp(ver.effective_at)}
                            </span>
                          </p>
                        </div>
                        <div class="col-start-2 row-start-1 flex items-center gap-1.5 sm:row-span-2">
                          <Show when={isWithdrawable(ver)}>
                            <Button
                              variant="ghost"
                              size="sm"
                              class="px-2.5 text-xs text-destructive hover:text-destructive"
                              disabled={busy() !== null}
                              onClick={() => void handleWithdraw(ver.version)}
                            >
                              <Undo2 class="size-3.5" aria-hidden="true" />
                              Withdraw
                            </Button>
                          </Show>
                          <Button
                            variant="outline"
                            size="sm"
                            class="text-xs"
                            disabled={busy() !== null}
                            onClick={() =>
                              void handleInspectVersion(ver.version)
                            }
                          >
                            <Eye class="size-3.5" aria-hidden="true" />
                            View
                          </Button>
                        </div>
                      </li>
                    )}
                  </For>
                </ul>
              </Show>
            </Show>
          </div>

          <Show when={selectedVersion()}>
            {(ver) => (
              <section class="overflow-hidden rounded-xl border border-border bg-card">
                <div class="flex items-center justify-between gap-3 border-b border-border bg-background/30 px-4 py-2 sm:px-5">
                  <p class="min-w-0 truncate text-xs text-muted-foreground">
                    <span class="font-mono font-semibold text-foreground">
                      v{ver().version}
                    </span>{" "}
                    · {ver().summary}
                  </p>
                  <Button
                    variant="ghost"
                    size="sm"
                    class="px-2.5 text-xs"
                    onClick={() => setSelectedVersion(null)}
                  >
                    Close
                  </Button>
                </div>
                <div class="max-h-120 overflow-y-auto p-5 sm:p-6">
                  <Markdown
                    source={ver().content}
                    class="mx-auto max-w-[72ch]"
                  />
                </div>
              </section>
            )}
          </Show>
        </div>
      </Show>

      <Show when={subTab() === "acceptances"}>
        <div class="overflow-hidden rounded-xl border border-border bg-card">
          <div class="flex flex-wrap items-center justify-between gap-4 border-b border-border px-4 py-4 sm:px-5">
            <dl class="flex flex-wrap items-center gap-x-8 gap-y-3">
              <Stat
                label="Active users"
                value={statsQuery().data?.active_users ?? 0}
              />
              <Stat
                label="Acceptances"
                value={acceptancesQuery().data?.length ?? 0}
              />
            </dl>
            <Button
              variant="outline"
              size="sm"
              disabled={busy() !== null}
              onClick={() => void handleExportCsv()}
            >
              <Download class="size-3.5" aria-hidden="true" />
              {busy() === "export" ? "Exporting…" : "Export CSV"}
            </Button>
          </div>

          <Show
            when={!acceptancesQuery().isPending}
            fallback={<ListSkeleton />}
          >
            <Show
              when={(acceptancesQuery().data?.length ?? 0) > 0}
              fallback={
                <Show
                  when={acceptancesQuery().isError}
                  fallback={
                    <EmptyState
                      variant="plain"
                      glow={false}
                      class="[&_h3]:font-heading [&_h3]:text-sm [&_p]:text-xs"
                      title="No acceptances yet"
                      description="They appear here as people agree to this document."
                    />
                  }
                >
                  <LoadError
                    variant="plain"
                    what="acceptances"
                    error={acceptancesQuery().error}
                    onRetry={() => void acceptancesQuery().refetch()}
                  />
                </Show>
              }
            >
              <div
                class={cn(
                  "hidden border-b border-border bg-background/40 px-5 py-2 text-xs font-medium tracking-wider text-muted-foreground uppercase sm:grid",
                  acceptanceColumns,
                )}
              >
                <span>User</span>
                <span>Version</span>
                <span>Source</span>
                <span class="text-right">Accepted</span>
              </div>
              <ul class="divide-y divide-border text-xs">
                <For each={acceptancesQuery().data ?? []}>
                  {(acc) => (
                    <li
                      class={cn(
                        "grid grid-cols-[1fr_auto] items-center gap-x-4 gap-y-1.5 px-4 py-3 sm:px-5",
                        acceptanceColumns,
                      )}
                    >
                      <div class="flex min-w-0 items-center gap-3 max-sm:col-span-2">
                        <Avatar
                          name={acc.actor_email || "Deleted account"}
                          class="size-8 shrink-0 rounded-full border-none bg-accent/15 text-accent"
                        />
                        <div class="min-w-0">
                          <p class="truncate text-sm font-medium text-foreground">
                            {acc.actor_email || "Deleted account"}
                          </p>
                          <div class="flex items-center gap-1 font-mono text-muted-foreground">
                            <span class="truncate" title={acc.actor_id}>
                              {acc.actor_id.slice(0, 8)}…
                              {acc.actor_id.slice(-4)}
                            </span>
                            <CopyButton
                              size="sm"
                              class="size-5"
                              text={acc.actor_id}
                              label="Copy actor ID"
                              copiedLabel="Copied"
                            />
                          </div>
                        </div>
                      </div>
                      <div class="flex items-center gap-1.5 max-sm:pl-11">
                        <span class="font-mono font-medium text-foreground">
                          v{acc.version}
                        </span>
                        <span class="text-muted-foreground uppercase">
                          {acc.language}
                        </span>
                      </div>
                      <span class="truncate text-muted-foreground max-sm:hidden">
                        {ACCEPTANCE_SOURCES[acc.source] ?? acc.source}
                      </span>
                      <time
                        datetime={acc.accepted_at}
                        class="text-right text-muted-foreground tabular-nums"
                      >
                        {formatTimestamp(acc.accepted_at)}
                      </time>
                    </li>
                  )}
                </For>
              </ul>
            </Show>
          </Show>
        </div>
      </Show>
    </div>
  );
}

function ChangeOption(props: {
  value: LegalChange;
  selected: boolean;
  onSelect: () => void;
  title: string;
  description: JSX.Element;
}) {
  return (
    <label
      class={cn(
        "flex cursor-pointer items-start gap-3 rounded-xl border p-3.5 text-xs transition-colors has-focus-visible:ring-2 has-focus-visible:ring-ring",
        props.selected
          ? "border-accent/60 bg-accent/8"
          : "border-border bg-background/40 hover:border-input",
      )}
    >
      <input
        type="radio"
        name="legal-change"
        value={props.value}
        checked={props.selected}
        onChange={() => props.onSelect()}
        class="peer sr-only"
      />
      <span
        aria-hidden="true"
        class={cn(
          "mt-0.5 grid size-4 shrink-0 place-items-center rounded-full border-2 transition-colors",
          props.selected ? "border-accent" : "border-muted-foreground/60",
        )}
      >
        <Show when={props.selected}>
          <span class="size-1.5 rounded-full bg-accent" />
        </Show>
      </span>
      <span class="space-y-1">
        <span class="block text-sm font-medium text-foreground">
          {props.title}
        </span>
        <span class="block leading-relaxed text-muted-foreground">
          {props.description}
        </span>
      </span>
    </label>
  );
}

function Stat(props: { label: string; value: number }) {
  return (
    <div>
      <dt class="text-xs text-muted-foreground">{props.label}</dt>
      <dd class="font-heading text-xl font-semibold tracking-tight tabular-nums">
        {props.value.toLocaleString()}
      </dd>
    </div>
  );
}

function ListSkeleton() {
  return (
    <div class="space-y-3 p-4 sm:p-5">
      <Skeleton class="h-10 w-full" />
      <Skeleton class="h-10 w-full" />
      <Skeleton class="h-10 w-full" />
    </div>
  );
}
