import { createFileRoute, Link } from "@tanstack/solid-router";
import { legalText, useQuery } from "@trieoh/front-core-solid";
import { EmptyState, Markdown, Skeleton, cn } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import { LoadError } from "@/features/admin/shell/LoadError";
import FileText from "~icons/lucide/file-text";
import { PublicPage } from "@/features/admin/shell/PublicPage";
import { formatTimestamp } from "@/features/domains/model";
import {
  platformLegalDocumentQueryOptions,
  platformLegalVersionsQueryOptions,
  type PlatformLegalKind,
} from "@/features/tos/api";

export const Route = createFileRoute("/legal/$kind")({
  component: PlatformLegalPage,
});

const DOCUMENTS: { kind: PlatformLegalKind; title: string }[] = [
  { kind: "terms", title: "Terms of Service" },
  { kind: "privacy_policy", title: "Privacy Policy" },
  { kind: "project_agreement", title: "Project Agreement" },
];

const asideHeading =
  "mb-2 px-3 text-xs font-medium tracking-wider text-muted-foreground uppercase";

function PlatformLegalPage() {
  const params = Route.useParams();
  const kind = () => params().kind as PlatformLegalKind;
  const title = () =>
    DOCUMENTS.find((item) => item.kind === kind())?.title ?? "Legal document";

  const docQuery = useQuery(() => platformLegalDocumentQueryOptions(kind()));
  const versionsQuery = useQuery(() =>
    platformLegalVersionsQueryOptions(kind()),
  );

  return (
    <PublicPage
      seed={`legal-${kind()}`}
      icon={<FileText />}
      title={title()}
      meta={
        <Show when={docQuery().data}>
          {(doc) => (
            <span class="ix-monogram rounded-md border px-2 py-0.5 font-mono text-xs font-medium">
              v{doc().version}
            </span>
          )}
        </Show>
      }
      description={
        <Show when={docQuery().data}>
          {(doc) => <>Effective {formatTimestamp(doc().effective_at)}</>}
        </Show>
      }
    >
      <div class="grid items-start gap-7 lg:grid-cols-[minmax(0,1fr)_15rem] lg:gap-10">
        <Show
          when={docQuery().data}
          fallback={
            <Show
              when={docQuery().isPending}
              fallback={
                <Show
                  when={docQuery().isError}
                  fallback={
                    <EmptyState
                      glow={false}
                      class="[&_h3]:font-heading [&_h3]:text-base [&_p]:text-[13px]"
                      title="Not available yet"
                      description="This document has not been published."
                    />
                  }
                >
                  <LoadError
                    what="this document"
                    error={docQuery().error}
                    onRetry={() => void docQuery().refetch()}
                  />
                </Show>
              }
            >
              <div class="space-y-4 rounded-2xl border border-border bg-card p-6 sm:p-8">
                <Skeleton class="h-6 w-1/2" />
                <Skeleton class="h-4 w-full" />
                <Skeleton class="h-4 w-full" />
                <Skeleton class="h-4 w-3/4" />
              </div>
            </Show>
          }
        >
          {(doc) => (
            <article class="rounded-2xl border border-border bg-card p-5 sm:p-8">
              <Markdown
                source={legalText(doc(), "en").content}
                class="max-w-[72ch]"
              />
            </article>
          )}
        </Show>

        <aside class="space-y-7 lg:sticky lg:top-22">
          <nav aria-label="Legal documents">
            <h2 class={asideHeading}>Documents</h2>
            <ul class="space-y-1">
              <For each={DOCUMENTS}>
                {(item) => (
                  <li>
                    <Link
                      to="/legal/$kind"
                      params={{ kind: item.kind }}
                      aria-current={item.kind === kind() ? "page" : undefined}
                      class={cn(
                        "block rounded-md px-3 py-2 text-[13px] font-medium transition-colors",
                        item.kind === kind()
                          ? "bg-accent/10 text-accent"
                          : "text-muted-foreground hover:bg-foreground/5 hover:text-foreground",
                      )}
                    >
                      {item.title}
                    </Link>
                  </li>
                )}
              </For>
            </ul>
          </nav>

          <Show when={versionsQuery().data?.length}>
            <section>
              <h2 class={asideHeading}>Version history</h2>
              <ol class="space-y-4 px-3">
                <For each={versionsQuery().data ?? []}>
                  {(ver) => (
                    <li class="space-y-0.5 text-xs">
                      <p class="flex items-baseline justify-between gap-2">
                        <span class="font-mono font-semibold text-foreground">
                          v{ver.version}
                        </span>
                        <span class="text-muted-foreground">
                          {new Date(ver.effective_at).toLocaleDateString(
                            "en",
                            { dateStyle: "medium" },
                          )}
                        </span>
                      </p>
                      <p class="leading-relaxed text-muted-foreground">
                        {ver.summary}
                      </p>
                    </li>
                  )}
                </For>
              </ol>
            </section>
          </Show>
        </aside>
      </div>
    </PublicPage>
  );
}
