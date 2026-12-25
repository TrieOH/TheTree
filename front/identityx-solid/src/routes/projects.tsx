import { createFileRoute } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { listListedProjects } from "@trieoh/identityx-api";
import type { ListedProject } from "@trieoh/identityx-api/schemas";
import {
  Avatar,
  Badge,
  Button,
  Card,
  EmptyState,
  InputLabel,
  Skeleton,
} from "@trieoh/ui-solid";
import { createMemo, createSignal, For, Show } from "solid-js";
import ChevronLeft from "~icons/lucide/chevron-left";
import ChevronRight from "~icons/lucide/chevron-right";
import Globe from "~icons/lucide/globe";
import Search from "~icons/lucide/search";
import ShieldCheck from "~icons/lucide/shield-check";
import { Contour } from "@/features/admin/directory/DirectoryCard";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { LoadError } from "@/features/admin/shell/LoadError";
import { PublicPage } from "@/features/admin/shell/PublicPage";
import { artwork } from "@/features/profiles/model/artwork";

export const Route = createFileRoute("/projects")({
  component: PublicProjectsPage,
});

const grid = "grid gap-4 sm:grid-cols-2 lg:grid-cols-3";

function PublicProjectsPage() {
  const [search, setSearch] = createSignal("");
  // The cursor of every page opened so far; the last one is on screen.
  const [cursors, setCursors] = createSignal<string[]>([]);
  const cursor = () => cursors().at(-1);

  const query = useQuery(() => ({
    queryKey: ["public-projects", search(), cursor()] as const,
    queryFn: async ({ signal }) => {
      const res = await listListedProjects(
        { q: search().trim() || undefined, cursor: cursor() },
        { signal },
      );
      return res.status === 200 ? res.data : { items: [], next_cursor: null };
    },
  }));

  return (
    <PublicPage
      seed="public-projects"
      title="Projects on IdentityX"
      description="Public directory of apps built on IdentityX. “Verified” means the project completed identity checks. It is not an endorsement by TrieOH."
      aside={
        <InputLabel
          {...accessInput}
          name="q"
          label="Search projects"
          value={search()}
          onInput={(e) => {
            setSearch(e.currentTarget.value);
            setCursors([]);
          }}
          endAdornment={
            <Search
              class="mx-3 size-4 text-muted-foreground"
              aria-hidden="true"
            />
          }
        />
      }
    >
      <Show
        when={!query().isPending}
        fallback={
          <div class={grid}>
            <Skeleton class="h-36 rounded-xl" />
            <Skeleton class="h-36 rounded-xl" />
            <Skeleton class="h-36 rounded-xl" />
          </div>
        }
      >
        <Show
          when={(query().data?.items.length ?? 0) > 0}
          fallback={
            <Show
              when={query().isError}
              fallback={
                <EmptyState
                  glow={false}
                  class="[&_h3]:font-heading [&_h3]:text-base [&_p]:text-[13px]"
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
        >
          <div class={grid}>
            <For each={query().data?.items ?? []}>
              {(project) => <ProjectCard project={project} />}
            </For>
          </div>
        </Show>
      </Show>

      <Show when={cursors().length > 0 || query().data?.next_cursor}>
        <div class="mt-6 flex items-center justify-between">
          <Button
            variant="outline"
            size="sm"
            disabled={cursors().length === 0}
            onClick={() => setCursors((pages) => pages.slice(0, -1))}
          >
            <ChevronLeft class="size-3.5" aria-hidden="true" />
            Previous
          </Button>
          <Button
            variant="outline"
            size="sm"
            disabled={!query().data?.next_cursor}
            onClick={() => {
              const next = query().data?.next_cursor;
              if (next) setCursors((pages) => [...pages, next]);
            }}
          >
            Next
            <ChevronRight class="size-3.5" aria-hidden="true" />
          </Button>
        </div>
      </Show>
    </PublicPage>
  );
}

/** Same look as the console's directory cards, without the owner's details. */
function ProjectCard(props: { project: ListedProject }) {
  const pattern = createMemo(() => artwork(props.project.id));
  return (
    <Card class="relative isolate min-w-0 overflow-hidden rounded-xl">
      <article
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
            <h2
              class="truncate font-heading text-base leading-tight font-semibold tracking-[-0.035em]"
              title={props.project.name}
            >
              {props.project.name}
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
          <Show when={props.project.verified}>
            <Badge variant="success" class="gap-1 self-start">
              <ShieldCheck class="size-3" aria-hidden="true" />
              Verified
            </Badge>
          </Show>
        </div>
        <p class="line-clamp-3 text-[13px] leading-relaxed text-muted-foreground">
          {props.project.description || "No description."}
        </p>
      </article>
    </Card>
  );
}
