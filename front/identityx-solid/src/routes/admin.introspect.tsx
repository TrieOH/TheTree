import { artwork } from "@/features/profiles/model/artwork";
import { Contour } from "@/features/admin/directory/DirectoryCard";
import { createFileRoute } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Avatar, Badge, Button, CopyButton, cn } from "@trieoh/ui-solid";
import { For, Show, createMemo, createSignal } from "solid-js";
import AlertCircle from "~icons/lucide/alert-circle";
import Box from "~icons/lucide/box";
import Code from "~icons/lucide/code-2";
import Eye from "~icons/lucide/eye";
import EyeOff from "~icons/lucide/eye-off";
import KeyRound from "~icons/lucide/key-round";
import ListTree from "~icons/lucide/list-tree";
import RefreshCw from "~icons/lucide/refresh-cw";
import ShieldCheck from "~icons/lucide/shield-check";
import X from "~icons/lucide/x";

export const Route = createFileRoute("/admin/introspect")({
  component: IntrospectPage,
});

function maskApiKey(rawKey: string): string {
  const parts = rawKey.split("_");
  if (parts.length >= 4) {
    const header = parts.slice(0, 3).join("_");
    const secret = parts.slice(3).join("_");
    const tail = secret.length > 4 ? secret.slice(-4) : "";
    return `${header}_••••${tail}`;
  }
  if (rawKey.length <= 8) return "••••••••";
  return `${rawKey.slice(0, 4)}••••${rawKey.slice(-4)}`;
}

function ClaimRow(props: {
  label: string;
  value: string;
  mono?: boolean;
  copy?: boolean;
}) {
  return (
    <div class="grid grid-cols-[120px_minmax(0,1fr)] items-center gap-4 px-5 py-3 text-xs sm:grid-cols-[150px_minmax(0,1fr)]">
      <dt class="font-medium text-muted-foreground">{props.label}</dt>
      <dd class="flex min-w-0 items-center justify-between gap-2">
        <span
          class={cn(
            "truncate text-foreground",
            props.mono && "font-mono text-[12px]",
          )}
          title={props.value}
        >
          {props.value}
        </span>
        <Show when={props.copy}>
          <CopyButton
            text={props.value}
            label={`Copy ${props.label.toLowerCase()}`}
            copiedLabel="Copied"
          />
        </Show>
      </dd>
    </div>
  );
}

function IntrospectPage() {
  const { auth } = useAuth();
  const [tab, setTab] = createSignal<"claims" | "raw">("claims");
  const [showApiKey, setShowApiKey] = createSignal(false);
  const [apiKey, setApiKey] = createSignal("");
  const [draftApiKey, setDraftApiKey] = createSignal("");

  const headerPattern = createMemo(() => artwork("introspect"));

  const query = useQuery(() => ({
    queryKey: ["introspect", apiKey()] as const,
    queryFn: () => auth.introspect(apiKey() || undefined),
    placeholderData: (previousData) => previousData,
    retry: 1,
  }));

  const introspectResponse = () => {
    const result = query().data;
    return result?.success ? result.data : undefined;
  };

  const introspectError = () => {
    const result = query().data;
    return result && !result.success ? result : undefined;
  };

  const cardPattern = createMemo(() =>
    artwork(introspectResponse()?.subject.id ?? "session"),
  );

  const rawJson = () => {
    const data = introspectResponse();
    return data ? JSON.stringify(data, null, 2) : "";
  };

  const metadataEntries = () => {
    const meta = introspectResponse()?.subject.metadata;
    if (!meta || typeof meta !== "object") return [];
    return Object.entries(meta).map(([k, v]) => [
      k,
      typeof v === "string" ? v : JSON.stringify(v),
    ]);
  };

  return (
    <>
      {/* IdentityX Topographic Header */}
      <header
        class="ix-org-header relative isolate overflow-hidden border-b border-border bg-card"
        style={{ "--hue": headerPattern().hue }}
      >
        <div class="absolute inset-y-0 right-0 -z-10 w-2/3 opacity-70 sm:w-1/2">
          <Contour path={headerPattern().d} />
        </div>
        <div class="mx-auto flex w-full max-w-350 flex-wrap items-center justify-between gap-3 px-4 py-4 sm:px-7 sm:py-5 xl:px-10">
          <div class="flex items-baseline gap-2">
            <h1 class="font-heading text-2xl font-[610] leading-tight tracking-[-0.04em] sm:text-[28px]">
              Introspect
            </h1>
            <span class="font-body text-sm font-medium text-muted-foreground">
              <span class="mr-2 text-muted-foreground/50 select-none" aria-hidden="true">
                ·
              </span>
              {apiKey() ? "X-API-KEY" : "Session"}
            </span>
          </div>

          <Button
            variant="outline"
            size="sm"
            disabled={query().isFetching}
            onClick={() => void query().refetch()}
          >
            <RefreshCw
              class={cn("size-3.5", query().isFetching && "animate-spin")}
            />
            Refresh
          </Button>
        </div>
      </header>

      {/* Asymmetric 2-Column Inspector */}
      <div class="mx-auto grid w-full max-w-350 items-start gap-6 px-4 py-6 sm:px-7 lg:grid-cols-[360px_minmax(0,1fr)] xl:px-10">
        {/* Left Rail: Credential Switcher (anchored) + Identity Pass */}
        <aside class="flex flex-col gap-4 lg:sticky lg:top-20">
          {/* Credential Source Switcher */}
          <form
            onSubmit={(event) => {
              event.preventDefault();
              setApiKey(draftApiKey().trim());
            }}
            class="rounded-2xl border border-border bg-card p-4"
          >
            <div class="mb-3 flex h-5 items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <KeyRound class="size-3.5 text-accent" />
                <span class="font-heading text-xs font-semibold tracking-wider text-muted-foreground uppercase">
                  Inspect API Key
                </span>
              </div>
              <Show when={apiKey()}>
                <button
                  type="button"
                  onClick={() => {
                    setDraftApiKey("");
                    setApiKey("");
                  }}
                  class="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
                >
                  <X class="size-3" />
                  Use session
                </button>
              </Show>
            </div>

            <div class="relative">
              <input
                type={showApiKey() ? "text" : "password"}
                autocomplete="off"
                spellcheck={false}
                value={draftApiKey()}
                onInput={(event) => setDraftApiKey(event.currentTarget.value)}
                placeholder="Paste X-API-KEY…"
                class="h-9 w-full rounded-lg border border-border bg-background pr-9 pl-3 font-mono text-xs text-foreground outline-none transition-colors placeholder:font-sans placeholder:text-muted-foreground focus:border-accent"
              />
              <button
                type="button"
                onClick={() => setShowApiKey((prev) => !prev)}
                aria-label={showApiKey() ? "Hide API key" : "Show API key"}
                class="absolute top-1/2 right-2.5 -translate-y-1/2 text-muted-foreground transition-colors hover:text-foreground"
              >
                <Show when={showApiKey()} fallback={<Eye class="size-3.5" />}>
                  <EyeOff class="size-3.5" />
                </Show>
              </button>
            </div>

            <div class="mt-3 flex min-h-8 items-center justify-between gap-2">
              <Show
                when={apiKey()}
                fallback={
                  <span class="text-[11px] text-muted-foreground">
                    Leave empty for current session
                  </span>
                }
              >
                {(key) => (
                  <span class="inline-flex min-w-0 items-center gap-1.5 truncate font-mono text-[11px] text-muted-foreground">
                    <ShieldCheck class="size-3.5 shrink-0 text-accent" />
                    <span class="truncate">{maskApiKey(key())}</span>
                  </span>
                )}
              </Show>
              <Button
                type="submit"
                size="sm"
                disabled={draftApiKey().trim() === apiKey()}
              >
                Inspect
              </Button>
            </div>
          </form>

          {/* Identity Pass Card */}
          <Show
            when={!query().isPending && introspectResponse()}
            fallback={
              <Show when={query().isPending}>
                <div class="h-52 animate-pulse rounded-2xl border border-border bg-card" />
              </Show>
            }
          >
            {(data) => (
              <div
                class={cn(
                  "ix-org-header relative isolate overflow-hidden rounded-2xl border border-border bg-card transition-opacity",
                  query().isFetching && "opacity-60",
                )}
                style={{ "--hue": cardPattern().hue }}
              >
                <div class="pointer-events-none absolute inset-0 -z-10 opacity-55">
                  <Contour path={cardPattern().d} />
                </div>

                <div class="flex items-center justify-between gap-3 p-5 pb-4">
                  <Show
                    when={data().subject.type === "human"}
                    fallback={
                      <span class="grid size-12 shrink-0 place-items-center rounded-xl border border-border bg-background/80 text-accent backdrop-blur-xs">
                        <Box class="size-5" />
                      </span>
                    }
                  >
                    <Avatar
                      name={data().subject.email || data().subject.id}
                      class="size-12 shrink-0 rounded-full border border-border bg-accent/15 text-accent"
                    />
                  </Show>
                  <span class="text-xs font-medium capitalize text-muted-foreground">
                    {data().subject.type} · {data().cred.type}
                  </span>
                </div>

                <div class="px-5 pb-5">
                  <p
                    class="truncate font-heading text-lg font-semibold tracking-tight text-foreground"
                    title={data().subject.email || data().subject.id}
                  >
                    {data().subject.email || data().subject.id}
                  </p>
                  <p class="mt-0.5 text-xs text-muted-foreground">
                    {data().subject.project_id
                      ? "Project-scoped identity"
                      : "Platform identity"}
                  </p>
                </div>

                <div class="flex items-center justify-between gap-2 border-t border-border/80 bg-background/60 px-5 py-2.5 backdrop-blur-xs">
                  <span
                    class="truncate font-mono text-[11px] text-muted-foreground"
                    title={data().subject.id}
                  >
                    {data().subject.id}
                  </span>
                  <CopyButton
                    text={data().subject.id}
                    label="Copy subject ID"
                    copiedLabel="Copied"
                  />
                </div>
              </div>
            )}
          </Show>
        </aside>

        {/* Right Main Panel: Claims / Raw JSON */}
        <section class="min-w-0">
          <Show when={query().isPending}>
            <div class="h-80 animate-pulse rounded-2xl border border-border bg-card" />
          </Show>

          <Show
            when={!query().isPending && query().isError && !introspectResponse()}
          >
            <div class="flex flex-col items-center gap-3 rounded-2xl border border-destructive/30 bg-destructive/5 px-6 py-12 text-center">
              <AlertCircle class="size-6 text-destructive" />
              <div class="space-y-1">
                <p class="font-heading text-sm font-semibold text-foreground">
                  Failed to introspect
                </p>
                <p class="text-xs text-muted-foreground">
                  {query().error instanceof Error
                    ? query().error.message
                    : "An unexpected error occurred."}
                </p>
              </div>
              <Button
                variant="outline"
                size="sm"
                onClick={() => void query().refetch()}
              >
                <RefreshCw class="size-3.5" />
                Try again
              </Button>
            </div>
          </Show>

          <Show when={!query().isPending && introspectError()}>
            {(err) => (
              <div class="flex flex-col items-center gap-3 rounded-2xl border border-destructive/30 bg-destructive/5 px-6 py-12 text-center">
                <AlertCircle class="size-6 text-destructive" />
                <div class="max-w-md space-y-2">
                  <p class="font-heading text-sm font-semibold text-foreground">
                    Introspect failed
                  </p>
                  <p class="text-xs text-muted-foreground">
                    {err().message || "Unable to introspect this credential."}
                  </p>
                  <Show when={err().code > 0}>
                    <Badge variant="muted" shape="soft" class="font-mono">
                      HTTP {err().code}
                    </Badge>
                  </Show>
                </div>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => void query().refetch()}
                >
                  <RefreshCw class="size-3.5" />
                  Try again
                </Button>
              </div>
            )}
          </Show>

          <Show when={!query().isPending && introspectResponse()}>
            {(data) => (
              <div
                class={cn(
                  "overflow-hidden rounded-2xl border border-border bg-card transition-opacity",
                  query().isFetching && "opacity-60",
                )}
              >
                {/* Panel Toolbar */}
                <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-2.5">
                  <div
                    role="tablist"
                    aria-label="Introspect view"
                    class="inline-flex items-center gap-1"
                  >
                    <button
                      type="button"
                      role="tab"
                      aria-selected={tab() === "claims"}
                      onClick={() => setTab("claims")}
                      class={cn(
                        "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition-colors",
                        tab() === "claims"
                          ? "bg-accent/12 text-accent"
                          : "text-muted-foreground hover:bg-foreground/5 hover:text-foreground",
                      )}
                    >
                      <ListTree class="size-3.5" />
                      Claims
                    </button>
                    <button
                      type="button"
                      role="tab"
                      aria-selected={tab() === "raw"}
                      onClick={() => setTab("raw")}
                      class={cn(
                        "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition-colors",
                        tab() === "raw"
                          ? "bg-accent/12 text-accent"
                          : "text-muted-foreground hover:bg-foreground/5 hover:text-foreground",
                      )}
                    >
                      <Code class="size-3.5" />
                      Raw JSON
                    </button>
                  </div>

                  <CopyButton
                    text={rawJson()}
                    label="Copy JSON"
                    copiedLabel="Copied"
                  />
                </div>

                {/* Panel Body */}
                <Show
                  when={tab() === "claims"}
                  fallback={
                    <pre class="max-h-136 overflow-auto bg-background/50 p-5 font-mono text-xs leading-relaxed text-foreground">
                      {rawJson()}
                    </pre>
                  }
                >
                  <div class="divide-y divide-border">
                    <div>
                      <div class="bg-muted/30 px-5 py-2 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
                        Subject
                      </div>
                      <dl class="divide-y divide-border/60">
                        <ClaimRow
                          label="ID"
                          value={data().subject.id}
                          mono
                          copy
                        />
                        <ClaimRow label="Type" value={data().subject.type} />
                        <Show when={data().subject.email}>
                          {(email) => (
                            <ClaimRow label="Email" value={email()} copy />
                          )}
                        </Show>
                        <ClaimRow
                          label="Project"
                          value={data().subject.project_id ?? "Platform"}
                          mono={Boolean(data().subject.project_id)}
                          copy={Boolean(data().subject.project_id)}
                        />
                      </dl>
                    </div>

                    <div>
                      <div class="bg-muted/30 px-5 py-2 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
                        Credential
                      </div>
                      <dl class="divide-y divide-border/60">
                        <ClaimRow
                          label="ID"
                          value={data().cred.id}
                          mono
                          copy
                        />
                        <ClaimRow label="Type" value={data().cred.type} />
                        <ClaimRow
                          label="Source"
                          value={apiKey() ? "X-API-KEY" : "Session cookie"}
                          mono
                        />
                      </dl>
                    </div>

                    <Show when={metadataEntries().length > 0}>
                      <div>
                        <div class="bg-muted/30 px-5 py-2 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
                          Metadata
                        </div>
                        <dl class="divide-y divide-border/60">
                          <For each={metadataEntries()}>
                            {([key, val]) => (
                              <ClaimRow label={key} value={val} mono copy />
                            )}
                          </For>
                        </dl>
                      </div>
                    </Show>
                  </div>
                </Show>
              </div>
            )}
          </Show>
        </section>
      </div>
    </>
  );
}
