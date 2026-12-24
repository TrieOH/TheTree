import { useQuery } from "@trieoh/front-core-solid";
import { getFieldErrors } from "@trieoh/front-core-solid/effect-schema";
import { publishProjectLegalDocument } from "@trieoh/identityx-api";
import type { LegalDocument } from "@trieoh/identityx-api/schemas";
import { Avatar, Badge, Button, Checkbox, cn, CopyButton, EmptyState, InputLabel, toast } from "@trieoh/ui-solid";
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
  projectTosStatsQueryOptions,
  tosKeys,
} from "../api";
import { tosSchema } from "../model";
import { TosEditor } from "./TosEditor";

const TOS_DEFAULT = `# Terms of Service

By accessing or using this service, you agree to be bound by these Terms of Service.

## 1. Accounts & Security

You are responsible for maintaining the confidentiality of your account credentials and for all activity under your account.

## 2. Privacy & Data

We process personal data in accordance with applicable data protection laws (including LGPD).

## 3. Changes to Terms

We may update these terms from time to time. Existing users will be notified 30 days before changes take effect.`;

const SOURCE_LABELS: Record<string, string> = {
  sign_up: "Sign-up",
  set_password: "First password",
  signed_in: "Signed in",
};

export function ProjectTosPage(props: { projectId: string }) {
  const tosQuery = useQuery(() => projectTosQueryOptions(props.projectId));
  const statsQuery = useQuery(() => projectTosStatsQueryOptions(props.projectId));
  const acceptancesQuery = useQuery(() => ({
    ...projectTosAcceptancesQueryOptions(props.projectId),
    enabled: Boolean(tosQuery().data),
  }));

  const [tab, setTab] = createSignal<"document" | "acceptances">("document");
  const [draft, setDraft] = createSignal<{
    projectId: string;
    content: string;
  }>();
  const [summary, setSummary] = createSignal("");
  // A revision asks nobody to accept again; a first version is always a major.
  const [revision, setRevision] = createSignal(false);
  const [errors, setErrors] = createSignal<{
    summary?: string;
    content?: string;
  }>({});
  const [saving, setSaving] = createSignal(false);

  const serverTos = () => tosQuery().data ?? null;
  const content = () => {
    const d = draft();
    if (d?.projectId === props.projectId) return d.content;
    return serverTos()?.content ?? TOS_DEFAULT;
  };
  const setContent = (value: string) => {
    setDraft({ projectId: props.projectId, content: value });
    setErrors({});
  };
  const discard = () => {
    setDraft(undefined);
    setSummary("");
    setRevision(false);
    setErrors({});
  };
  const isDirty = () =>
    !serverTos()
      ? Boolean(content().trim())
      : content() !== serverTos()!.content;

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (saving()) return;
    const input = { summary: summary().trim(), content: content().trim() };
    const parsed = tosSchema.safeParse(input);
    if (!parsed.success) {
      setErrors(getFieldErrors<{ summary: string; content: string }>(parsed));
      return;
    }

    setSaving(true);
    try {
      const change = serverTos() && revision() ? "revision" : "major";
      // The owner confirms how many people a major reaches: the number the
      // footer shows.
      const affected_users =
        change === "major" ? statsQuery().data?.active_users : undefined;
      const res = await publishProjectLegalDocument(props.projectId, "terms", {
        ...input,
        change,
        affected_users,
      });

      if (res.status === 200) {
        appQueryClient.setQueryData<LegalDocument | null>(
          tosKeys.project(props.projectId),
          res.data,
        );
        discard();
        toast.success(`Terms v${res.data.version} published.`);
      }
    } catch (err) {
      void statsQuery().refetch();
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
                  <span class="rounded bg-muted px-1.5 py-0.5 text-xs text-muted-foreground">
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
                      Draft document (Markdown)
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
                        · Published {formatTimestamp(tos().published_at)}
                      </span>
                    </>
                  )}
                </Show>
              </div>
            </div>

            {/* What changed, and the text */}
            <div class="flex flex-col gap-4 p-4 sm:p-5">
              <InputLabel
                label="What changed"
                placeholder="First version."
                value={summary()}
                onInput={(e) => setSummary(e.currentTarget.value)}
                error={errors().summary}
                disabled={saving()}
              />
              <Show when={serverTos()}>
                <Checkbox
                  variant="plain"
                  size="sm"
                  checked={revision()}
                  onChange={setRevision}
                  disabled={saving()}
                  label="Small fix"
                  description="It applies at once, and nobody is emailed or has to accept again."
                />
              </Show>
              <div>
                <TosEditor
                  value={content()}
                  onChange={setContent}
                  disabled={saving()}
                />
                <Show when={errors().content}>
                  {(err) => (
                    <p class="mt-1.5 text-xs text-destructive" role="alert">
                      {err()}
                    </p>
                  )}
                </Show>
              </div>
            </div>

            {/* Footer */}
            <div class="flex flex-wrap items-center justify-between gap-3 border-t border-border bg-background/30 px-4 py-3 sm:px-5">
              <p class="text-xs text-muted-foreground">
                {serverTos() && revision()
                  ? "A small fix applies at once."
                  : `Publishing emails a change notice to your project's ${statsQuery().data?.active_users ?? 0} active users and takes effect in 30 days. Only the project's owner can do it.`}
              </p>
              <div class="flex shrink-0 items-center gap-2">
                <Show when={isDirty()}>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={saving()}
                    onClick={discard}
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
                  {saving() ? "Publishing..." : "Publish"}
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
                <EmptyState
                  variant="plain"
                  title={
                    acceptancesQuery().isPending
                      ? "Loading acceptances..."
                      : "No users have accepted the terms yet."
                  }
                />
              }
            >
              <div class="hidden grid-cols-[minmax(0,1.4fr)_80px_130px_160px] gap-4 border-b border-border bg-background/40 px-5 py-2 text-xs font-medium uppercase tracking-wider text-muted-foreground sm:grid">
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
                            <div class="flex items-center gap-1 font-mono text-xs text-muted-foreground">
                              <span>
                                sha256:{item.content_hash.slice(0, 12)}…
                              </span>
                              <CopyButton
                                text={item.content_hash}
                                label="Copy content hash"
                                copiedLabel="Copied"
                              />
                            </div>
                          </div>
                        </div>
                        <div class="pl-11 sm:pl-0">
                          <Badge variant="muted">v{item.version}</Badge>
                        </div>
                        <div class="pl-11 sm:pl-0">
                          <Badge variant="success">
                            {SOURCE_LABELS[item.source] ?? item.source}
                          </Badge>
                        </div>
                        <span class="pl-11 text-xs text-muted-foreground sm:pl-0">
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
