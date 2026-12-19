import { useQuery } from "@trieoh/front-core-solid";
import { getFieldErrors } from "@trieoh/front-core-solid/effect-schema";
import { postProjectTos, putProjectTos } from "@trieoh/identityx-api";
import type { ProjectTos } from "@trieoh/identityx-api/schemas";
import {
  Avatar,
  Badge,
  Button,
  cn,
  CopyButton,
  toast,
} from "@trieoh/ui-solid";
import { createMemo, createSignal, For, Show } from "solid-js";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import Eye from "~icons/lucide/eye";
import FileText from "~icons/lucide/file-text";
import Pencil from "~icons/lucide/pencil";
import Save from "~icons/lucide/save";
import Users from "~icons/lucide/users";
import { httpMessage } from "@/features/admin/shell/errors";
import { formatTimestamp } from "@/features/domains/model";
import { appQueryClient } from "@/shared/lib/query-client";
import {
  projectTosAcceptancesQueryOptions,
  projectTosQueryOptions,
  tosKeys,
} from "../api";
import { tosSchema } from "../model";
import { TosEditor } from "./TosEditor";

const TOS_DEFAULT = `<h1>Terms of Service</h1>
<p>By accessing or using this service, you agree to be bound by these Terms of Service.</p>

<h2>1. Accounts &amp; Security</h2>
<p>You are responsible for maintaining the confidentiality of your account credentials and for all activity under your account.</p>

<h2>2. Privacy &amp; Data</h2>
<p>We process personal data in accordance with applicable data protection laws (including LGPD).</p>

<h2>3. Changes to Terms</h2>
<p>We may update these terms from time to time. Existing users will be notified 30 days before changes take effect.</p>`;

function renderTosPreview(content: string): string {
  const isHtml = /<[a-z][\s\S]*>/i.test(content);
  const body = isHtml
    ? content
    : content
        .replaceAll("&", "&amp;")
        .replaceAll("<", "&lt;")
        .replaceAll(">", "&gt;");
  return `<!doctype html><html><body style="font-family:system-ui,-apple-system,sans-serif;padding:24px;line-height:1.65;color:#18181b;margin:0;font-size:14px;${isHtml ? "" : "white-space:pre-wrap;"}">${body}</body></html>`;
}

export function ProjectTosPage(props: { projectId: string }) {
  const tosQuery = useQuery(() => projectTosQueryOptions(props.projectId));
  const acceptancesQuery = useQuery(() => ({
    ...projectTosAcceptancesQueryOptions(props.projectId),
    enabled: Boolean(tosQuery().data),
  }));

  const [tab, setTab] = createSignal<"document" | "acceptances">("document");
  const [viewMode, setViewMode] = createSignal<"edit" | "preview">("edit");
  const [draft, setDraft] = createSignal<{
    projectId: string;
    content: string;
  }>();
  const [contentError, setContentError] = createSignal<string>();
  const [saving, setSaving] = createSignal(false);

  const serverTos = () => tosQuery().data ?? null;
  const content = () => {
    const d = draft();
    if (d?.projectId === props.projectId) return d.content;
    return serverTos()?.content ?? TOS_DEFAULT;
  };
  const setContent = (value: string) => {
    setDraft({ projectId: props.projectId, content: value });
    setContentError(undefined);
  };
  const isDirty = () =>
    !serverTos()
      ? Boolean(content().trim())
      : content() !== serverTos()!.content;
  const previewHtml = createMemo(() => renderTosPreview(content()));

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (saving()) return;
    const parsed = tosSchema.safeParse({ content: content().trim() });
    if (!parsed.success) {
      const errors = getFieldErrors<{ content: string }>(parsed);
      setContentError(errors.content ?? "Enter the terms of service content.");
      return;
    }

    setSaving(true);
    try {
      const existing = serverTos();
      const res = existing
        ? await putProjectTos(props.projectId, { content: content().trim() })
        : await postProjectTos(props.projectId, { content: content().trim() });

      if (res.status === 200) {
        const saved: ProjectTos = res.data;
        appQueryClient.setQueryData<ProjectTos | null>(
          tosKeys.project(props.projectId),
          saved,
        );
        setDraft(undefined);
        toast.success(
          existing
            ? `Terms updated to v${saved.version}.`
            : "Terms of service v1 published.",
        );
      }
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to publish terms of service.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div class="flex flex-col gap-5">
      {/* Header */}
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div class="flex items-center gap-2">
            <h1 class="font-heading text-xl font-semibold tracking-tight">
              Terms of service
            </h1>
            <Show
              when={serverTos()}
              fallback={<Badge variant="muted">Not configured</Badge>}
            >
              {(tos) => <Badge variant="success">v{tos().version}</Badge>}
            </Show>
            <Show when={isDirty()}>
              <Badge variant="warning">Unsaved</Badge>
            </Show>
          </div>
          <p class="mt-0.5 text-xs text-muted-foreground">
            Publish and version your project&apos;s terms of service and audit
            user acceptances.
          </p>
        </div>

        <Show when={serverTos()}>
          <div class="grid w-full grid-cols-2 rounded-lg border border-border bg-card p-1 sm:inline-flex sm:w-auto">
            <button
              type="button"
              class={cn(
                "inline-flex items-center justify-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
                tab() === "document"
                  ? "bg-accent/15 text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
              onClick={() => setTab("document")}
            >
              <FileText class="size-3.5" aria-hidden="true" />
              Document
            </button>
            <button
              type="button"
              class={cn(
                "inline-flex items-center justify-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
                tab() === "acceptances"
                  ? "bg-accent/15 text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
              onClick={() => setTab("acceptances")}
            >
              <Users class="size-3.5" aria-hidden="true" />
              Acceptances
              <Show when={acceptancesQuery().data}>
                {(list) => (
                  <span class="rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">
                    {list().length}
                  </span>
                )}
              </Show>
            </button>
          </div>
        </Show>
      </div>

      <Show
        when={!tosQuery().isError || tosQuery().data !== undefined}
        fallback={
          <div
            role="alert"
            class="rounded-xl border border-border bg-card p-5 text-sm text-muted-foreground"
          >
            Could not load terms of service.{" "}
            <Button
              variant="outline"
              size="sm"
              class="ml-2"
              onClick={() => void tosQuery().refetch()}
            >
              Try again
            </Button>
          </div>
        }
      >
        <Show when={tab() === "document" || !serverTos()}>
          <form
            onSubmit={(e) => void save(e)}
            class="overflow-hidden rounded-xl border border-border bg-card"
          >
            {/* Card toolbar */}
            <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-background/30 px-4 py-2.5 sm:px-5">
              <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                <Show
                  when={serverTos()}
                  fallback={
                    <span class="font-medium text-foreground">
                      Draft document (plain text or HTML)
                    </span>
                  }
                >
                  {(tos) => (
                    <>
                      <span class="inline-flex items-center gap-1.5 font-medium text-foreground">
                        <CheckCircle2
                          class="size-3.5 text-success"
                          aria-hidden="true"
                        />
                        v{tos().version}
                      </span>
                      <span>
                        Effective {formatTimestamp(tos().effective_at)}
                      </span>
                      <span class="hidden sm:inline">
                        · Updated {formatTimestamp(tos().updated_at)}
                      </span>
                    </>
                  )}
                </Show>
              </div>

              <div class="flex items-center gap-2">
                <div class="inline-flex rounded-md border border-border bg-card p-0.5">
                  <button
                    type="button"
                    class={cn(
                      "inline-flex items-center gap-1 rounded px-2 py-1 text-xs font-medium transition-colors",
                      viewMode() === "edit"
                        ? "bg-accent/15 text-foreground"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                    onClick={() => setViewMode("edit")}
                  >
                    <Pencil class="size-3" aria-hidden="true" />
                    Edit
                  </button>
                  <button
                    type="button"
                    class={cn(
                      "inline-flex items-center gap-1 rounded px-2 py-1 text-xs font-medium transition-colors",
                      viewMode() === "preview"
                        ? "bg-accent/15 text-foreground"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                    onClick={() => setViewMode("preview")}
                  >
                    <Eye class="size-3" aria-hidden="true" />
                    Preview
                  </button>
                </div>
              </div>
            </div>

            {/* Editor and Preview */}
            <div class="p-4 sm:p-5">
              <div class={viewMode() === "edit" ? "block" : "hidden"}>
                <TosEditor
                  value={content()}
                  onChange={setContent}
                  disabled={saving()}
                />
                <Show when={contentError()}>
                  {(err) => (
                    <p class="mt-1.5 text-xs text-destructive" role="alert">
                      {err()}
                    </p>
                  )}
                </Show>
              </div>
              <div class={viewMode() === "preview" ? "block" : "hidden"}>
                <Show
                  when={content().trim()}
                  fallback={
                    <div class="flex h-[380px] items-center justify-center rounded-lg border border-dashed border-border text-xs text-muted-foreground">
                      Nothing to preview yet.
                    </div>
                  }
                >
                  <iframe
                    title="Terms of service preview"
                    sandbox=""
                    srcdoc={previewHtml()}
                    class="h-[380px] w-full rounded-lg border border-border bg-white"
                  />
                </Show>
              </div>
            </div>

            {/* Footer */}
            <div class="flex flex-wrap items-center justify-between gap-3 border-t border-border bg-background/30 px-4 py-3 sm:px-5">
              <p class="text-[11px] text-muted-foreground">
                Publishing emails existing human users a change notice and takes
                effect in 30 days.
              </p>
              <div class="flex shrink-0 items-center gap-2">
                <Show when={isDirty()}>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={saving()}
                    onClick={() => {
                      setDraft(undefined);
                      setContentError(undefined);
                    }}
                  >
                    Discard
                  </Button>
                </Show>
                <Button
                  type="submit"
                  size="sm"
                  disabled={!isDirty() || saving()}
                >
                  <Save class="size-3.5" aria-hidden="true" />
                  {saving()
                    ? "Publishing..."
                    : serverTos()
                      ? `Publish v${serverTos()!.version + 1}`
                      : "Publish v1"}
                </Button>
              </div>
            </div>
          </form>
        </Show>

        <Show when={tab() === "acceptances" && serverTos()}>
          <div class="overflow-hidden rounded-xl border border-border bg-card">
            <Show
              when={(acceptancesQuery().data?.length ?? 0) > 0}
              fallback={
                <div class="p-8 text-center text-sm text-muted-foreground">
                  {acceptancesQuery().isPending
                    ? "Loading acceptances..."
                    : "No users have accepted the terms yet."}
                </div>
              }
            >
              <div class="hidden grid-cols-[minmax(0,1.4fr)_80px_130px_160px] gap-4 border-b border-border bg-background/40 px-5 py-2 text-[11px] font-medium uppercase tracking-wider text-muted-foreground sm:grid">
                <span>Actor</span>
                <span>Version</span>
                <span>Source</span>
                <span>Accepted</span>
              </div>
              <div class="divide-y divide-border text-xs">
                <For each={acceptancesQuery().data ?? []}>
                  {(item) => {
                    const label = item.actor_email || item.actor_id;
                    return (
                      <div class="grid grid-cols-1 gap-2 px-4 py-3 sm:grid-cols-[minmax(0,1.4fr)_80px_130px_160px] sm:items-center sm:gap-4 sm:px-5">
                        <div class="flex min-w-0 items-center gap-3">
                          <Avatar
                            name={label}
                            class="size-8 shrink-0 rounded-full border-none bg-accent/15 text-accent"
                          />
                          <div class="min-w-0">
                            <p class="truncate text-sm font-medium text-foreground">
                              {label}
                            </p>
                            <div class="flex items-center gap-1 font-mono text-[11px] text-muted-foreground">
                              <span>sha256:{item.content_hash.slice(0, 12)}…</span>
                              <CopyButton
                                text={item.content_hash}
                                label="Copy content hash"
                                copiedLabel="Copied"
                              />
                            </div>
                          </div>
                        </div>
                        <div class="pl-11 sm:pl-0">
                          <Badge variant="muted">v{item.tos_version}</Badge>
                        </div>
                        <div class="pl-11 sm:pl-0">
                          <Badge
                            variant={
                              item.source === "clickwrap"
                                ? "success"
                                : "outline"
                            }
                          >
                            {item.source === "clickwrap"
                              ? "Clickwrap"
                              : "Continued use"}
                          </Badge>
                        </div>
                        <span class="pl-11 text-[11px] text-muted-foreground sm:pl-0">
                          {formatTimestamp(item.accepted_at)}
                        </span>
                      </div>
                    );
                  }}
                </For>
              </div>
            </Show>
          </div>
        </Show>
      </Show>
    </div>
  );
}
