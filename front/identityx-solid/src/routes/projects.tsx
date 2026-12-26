import { createFileRoute, Link } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { listListedProjects } from "@trieoh/identityx-api";
import type { ListedProject } from "@trieoh/identityx-api/schemas";
import {
  Avatar,
  buttonVariants,
  Card,
  cn,
  PaginatedContainer,
} from "@trieoh/ui-solid";
import { createMemo, createSignal, For, Show } from "solid-js";
import Verified from "~icons/lucide/badge-check";
import Flag from "~icons/lucide/flag";
import Globe from "~icons/lucide/globe";
import Layers from "~icons/lucide/layers";
import { Contour } from "@/features/admin/directory/DirectoryCard";
import { AdminEmptyState } from "@/features/admin/shell/AdminEmptyState";
import { LoadError } from "@/features/admin/shell/LoadError";
import { PublicPage } from "@/features/admin/shell/PublicPage";
import { artwork } from "@/features/profiles/model/artwork";

export const Route = createFileRoute("/projects")({
  component: PublicProjectsPage,
});

const PAGE_SIZE = 12;

function PublicProjectsPage() {
  const [search, setSearch] = createSignal("");
  // The cursor of every page opened so far; the last one is on screen.
  const [cursors, setCursors] = createSignal<string[]>([]);
  const cursor = () => cursors().at(-1);
  const page = () => cursors().length + 1;

  const query = useQuery(() => ({
    queryKey: ["public-projects", search(), cursor()] as const,
    queryFn: async ({ signal }) => {
      const res = await listListedProjects(
        { q: search().trim() || undefined, cursor: cursor(), limit: PAGE_SIZE },
        { signal },
      );
      return res.status === 200 ? res.data : { items: [], next_cursor: null };
    },
    // Keeps the cards in place while the next page or search arrives.
    placeholderData: (previous) => previous,
  }));
  const projects = () => query().data?.items ?? [];
  const nextCursor = () => query().data?.next_cursor;

  function openPage(target: number) {
    if (target < page())
      return setCursors((pages) => pages.slice(0, target - 1));
    const next = nextCursor();
    if (next) setCursors((pages) => [...pages, next]);
  }

  return (
    <PublicPage
      wide
      seed="public-projects"
      icon={<Layers />}
      title="Projects on IdentityX"
      description={
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
          <p>Public directory of apps built on IdentityX.</p>
          <p class="flex items-start gap-1.5">
            <Verified class={cn(verifiedClass, "mt-0.75")} aria-hidden="true" />
            Completed identity checks. Not an endorsement by TrieOH.
          </p>
        </div>
      }
      action={
        <Link
          to="/report"
          class={cn(buttonVariants({ variant: "outline" }), "max-sm:px-3")}
        >
          <Flag class="size-3.5" aria-hidden="true" />
          <span class="max-sm:sr-only">Report a project</span>
        </Link>
      }
    >
      <PaginatedContainer<ListedProject>
        items={projects()}
        pagination={
          projects().length > 0
            ? {
                page: page(),
                pageSize: PAGE_SIZE,
                hasNextPage: !!nextCursor(),
                onPageChange: openPage,
              }
            : undefined
        }
        // The search is disabled while an empty list loads, which would drop its focus.
        loading={
          query().isPending || (projects().length > 0 && query().isFetching)
        }
        filterValue={search()}
        onFilterChange={(value) => {
          setSearch(value);
          setCursors([]);
        }}
        filterPlaceholder="Search projects"
        itemLabel="projects"
        locale="en"
        layout="grid"
        minItemWidth="17.5rem"
        gap="4"
        renderItems={(items) => (
          <For each={items}>
            {(project) => <ProjectCard project={project} />}
          </For>
        )}
        emptyState={
          <Show
            when={query().isError}
            fallback={
              <AdminEmptyState
                title={
                  search().trim() ? "No projects found" : "No projects yet"
                }
                description={
                  search().trim()
                    ? "Try another name."
                    : "Listed projects will appear here."
                }
              />
            }
          >
            <LoadError
              what="projects"
              error={query().error}
              onRetry={() => void query().refetch()}
            />
          </Show>
        }
      />
    </PublicPage>
  );
}

const verifiedClass =
  "size-4 shrink-0 text-emerald-400 light:text-emerald-700";

/** Same look as the console's directory cards, without the owner's details. */
function ProjectCard(props: { project: ListedProject }) {
  const pattern = createMemo(() => artwork(props.project.id));
  return (
    <Card class="relative isolate overflow-hidden">
      <div
        class="ix-entry-main flex h-full flex-col gap-3 p-4"
        style={{ "--hue": pattern().hue }}
      >
        <Contour path={pattern().d} />
        <div class="flex min-w-0 items-center gap-3">
          <Avatar
            name={props.project.name}
            src={resolveStorageUrl(props.project.logo_url) || undefined}
            class="ix-monogram size-10 shrink-0 rounded-md font-heading text-base tracking-tight"
          />
          <div class="min-w-0 flex-1">
            <h2 class="flex min-w-0 items-center gap-1.5 font-heading text-base leading-tight font-semibold tracking-[-0.035em]">
              <span class="truncate" title={props.project.name}>
                {props.project.name}
              </span>
              <Show when={props.project.verified}>
                <span title="Verified project">
                  <Verified class={verifiedClass} aria-hidden="true" />
                  <span class="sr-only">Verified project</span>
                </span>
              </Show>
            </h2>
            <Show when={props.project.domain}>
              {(domain) => (
                <p class="mt-1 flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                  <Globe class="size-3.5 shrink-0" aria-hidden="true" />
                  <span class="truncate" title={domain()}>
                    {domain()}
                  </span>
                </p>
              )}
            </Show>
          </div>
        </div>
        <Show when={props.project.description}>
          <p class="line-clamp-2 text-[13px] leading-relaxed text-muted-foreground">
            {props.project.description}
          </p>
        </Show>
      </div>
    </Card>
  );
}
