import { useQuery } from "@trieoh/front-core-solid";
import { getFieldErrors } from "@trieoh/front-core-solid/effect-schema";
import { postProjectTos, putProjectTos } from "@trieoh/identityx-api";
import type { ProjectTos } from "@trieoh/identityx-api/schemas";
import { Badge, Button, cn, Textarea, toast } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import FileText from "~icons/lucide/file-text";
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

export function ProjectTosPage(props: { projectId: string }) {
  const tosQuery = useQuery(() => projectTosQueryOptions(props.projectId));
  const acceptancesQuery = useQuery(() => ({
    ...projectTosAcceptancesQueryOptions(props.projectId),
    enabled: Boolean(tosQuery().data),
  }));

  const [tab, setTab] = createSignal<"document" | "acceptances">("document");
  const [draft, setDraft] = createSignal<{
    projectId: string;
    content: string;
  }>();
  const [contentError, setContentError] = createSignal<string>();
  const [saving, setSaving] = createSignal(false);

  const serverTos = () => tosQuery().data ?? null;
  const content = () => {
    const d = draft();
    return d?.projectId === props.projectId
      ? d.content
      : (serverTos()?.content ?? "");
  };
  const setContent = (value: string) => {
    setDraft({ projectId: props.projectId, content: value });
    setContentError(undefined);
  };
  const isDirty = () => content() !== (serverTos()?.content ?? "");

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
            <div class="flex flex-col gap-3 p-4 sm:p-5">
              <Show when={serverTos()}>
                {(tos) => (
                  <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                    <span class="inline-flex items-center gap-1.5 text-foreground">
                      <CheckCircle2
                        class="size-3.5 text-success"
                        aria-hidden="true"
                      />
                      Version {tos().version}
                    </span>
                    <span>
                      Effective {formatTimestamp(tos().effective_at)}
                    </span>
                    <span>Updated {formatTimestamp(tos().updated_at)}</span>
                  </div>
                )}
              </Show>

              <div class="flex flex-col gap-1.5">
                <label
                  for="tos-content"
                  class="text-xs font-medium text-muted-foreground"
                >
                  Terms document (plain text or HTML)
                </label>
                <Textarea
                  id="tos-content"
                  rows={14}
                  disabled={saving()}
                  placeholder="Enter your project's Terms of Service..."
                  value={content()}
                  onInput={(e) => setContent(e.currentTarget.value)}
                  class="min-h-75 font-mono text-xs leading-relaxed"
                />
                <Show when={contentError()}>
                  {(err) => (
                    <p class="text-xs text-destructive" role="alert">
                      {err()}
                    </p>
                  )}
                </Show>
              </div>

              <p class="text-xs text-muted-foreground">
                Publishing a new version emails existing human users a change
                notice and takes effect in 30 days.
              </p>
            </div>

            <div class="flex flex-wrap items-center justify-end gap-2 border-t border-border bg-background/30 px-4 py-3 sm:px-5">
              <Show when={isDirty()}>
                <Button
                  type="button"
                  variant="ghost"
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
              <Button type="submit" size="sm" disabled={!isDirty() || saving()}>
                <Save class="size-3.5" aria-hidden="true" />
                {saving()
                  ? "Publishing..."
                  : serverTos()
                    ? `Publish v${serverTos()!.version + 1}`
                    : "Publish v1"}
              </Button>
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
                  {(item) => (
                    <div class="grid grid-cols-1 gap-2 px-4 py-3 sm:grid-cols-[minmax(0,1.4fr)_80px_130px_160px] sm:items-center sm:gap-4 sm:px-5">
                      <div class="min-w-0">
                        <p class="truncate font-medium text-foreground">
                          {item.actor_email || item.actor_id}
                        </p>
                        <p class="truncate font-mono text-[11px] text-muted-foreground">
                          sha256:{item.content_hash.slice(0, 12)}…
                        </p>
                      </div>
                      <div>
                        <Badge variant="muted">v{item.tos_version}</Badge>
                      </div>
                      <div>
                        <Badge
                          variant={
                            item.source === "clickwrap" ? "success" : "outline"
                          }
                        >
                          {item.source === "clickwrap"
                            ? "Clickwrap"
                            : "Continued use"}
                        </Badge>
                      </div>
                      <span class="text-muted-foreground">
                        {formatTimestamp(item.accepted_at)}
                      </span>
                    </div>
                  )}
                </For>
              </div>
            </Show>
          </div>
        </Show>
      </Show>
    </div>
  );
}
