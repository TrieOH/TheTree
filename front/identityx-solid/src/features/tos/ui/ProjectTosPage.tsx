import { LegalVersions } from "./LegalVersions";
import { LegalAcceptances } from "./LegalAcceptances";
import type { JSX } from "@solidjs/web";
import { useQuery } from "@trieoh/front-core-solid";
import { useLegalActions } from "../hooks/useLegalActions";
import type { LegalChange } from "@trieoh/identityx-api/schemas";
import {
  Badge,
  Button,
  InputLabel,
  Markdown,
  Tabs,
  Textarea,
  cn,
} from "@trieoh/ui-solid";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { SectionTabs } from "@/features/admin/shell/SectionTabs";
import { Show, createSignal } from "solid-js";
import Calendar from "~icons/lucide/calendar";
import CheckCircle2 from "~icons/lucide/check-circle-2";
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
import Users from "~icons/lucide/users";
import { formatTimestamp } from "@/features/domains/model";
import {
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

type DraftEdits = {
  content?: string;
  summary?: string;
  change?: LegalChange | "";
  effectiveAt?: string;
  publishOn?: string;
};

type SubTab = "editor" | "versions" | "acceptances";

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
  const [edits, setEdits] = createSignal<{ scope: string } & DraftEdits>({ scope: "" });
  const scopeKey = () => `${props.projectId}:${kind()}`;
  const currentEdit = () =>
    edits().scope === scopeKey() ? edits() : { scope: scopeKey() };

  const patchEdit = (patch: DraftEdits) => {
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
    currentEdit().effectiveAt ?? draftQuery().data?.effective_at?.slice(0, 10) ?? "";

  const publishOn = () =>
    currentEdit().publishOn ?? draftQuery().data?.publish_on ?? "";

  const actions = useLegalActions({
    projectId: () => props.projectId,
    kind, change, summary, content, effectiveAt, publishOn,
    draft: () => draftQuery().data,
    userCount: () => statsQuery().data?.active_users ?? 0,
    clear: () => setEdits({ scope: "" }),
  });
  const {
    activeUsers, busy, mismatchWarning, resetDocument,
    handleSaveDraft, handlePublish, handleSchedule, handleDeleteDraft,
    handleSendTestEmail, handleUnschedule, handleExportCsv,
  } = actions;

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
            resetDocument();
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
        <LegalVersions
          query={versionsQuery}
          liveVersion={docQuery().data?.version}
          actions={actions}
        />
      </Show>

      <Show when={subTab() === "acceptances"}>
        <LegalAcceptances
          projectId={props.projectId}
          kind={kind()}
          activeUsers={statsQuery().data?.active_users ?? 0}
          busy={busy()}
          onExport={handleExportCsv}
        />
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
