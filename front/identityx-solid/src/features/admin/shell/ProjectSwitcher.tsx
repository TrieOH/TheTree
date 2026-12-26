import { Link } from "@tanstack/solid-router";
import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import type { Project } from "@trieoh/identityx-api/schemas";
import { Avatar, Button, Popover } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import Check from "~icons/lucide/check";
import ChevronDown from "~icons/lucide/chevron-down";
import Layers from "~icons/lucide/layers";
import { projectActorsQueryOptions } from "@/features/projects/api";
import { appQueryClient } from "@/shared/lib/query-client";

/** The open project's name, which lists the others next to it. */
export function ProjectSwitcher(props: {
  project: Project;
  projects: Project[];
}) {
  return (
    <Popover
      align="start"
      width={266}
      ariaLabel="Switch project"
      class="p-1.5 font-body text-sm"
      trigger={(trigger) => (
        // Pulled left by its own padding, so the name starts where it does on
        // pages that show plain text here.
        <Button
          {...trigger}
          variant="ghost"
          class="-ml-1.5 min-w-0 shrink gap-2 px-1.5 font-normal aria-expanded:bg-muted sm:-ml-2.5 sm:px-2.5"
          aria-label={"Switch project, " + props.project.name}
        >
          <Layers class="size-4 shrink-0 text-accent" />
          <span class="truncate">{props.project.name}</span>
          <ChevronDown class="size-3.5 shrink-0 text-muted-foreground" />
        </Button>
      )}
    >
      {(close) => (
        <>
          <p class="px-2.5 py-2 text-xs text-muted-foreground">Your projects</p>
          <div class="max-h-64 overflow-auto">
            <For keyed each={props.projects}>
              {(item) => {
                const prefetchProject = () => {
                  void appQueryClient
                    .query(projectActorsQueryOptions(item.id))
                    .catch(() => {});
                };
                return (
                  <Link
                    to="/admin/projects/$projectID"
                    params={{ projectID: item.id }}
                    onClick={() => close()}
                    onMouseEnter={prefetchProject}
                    onFocus={prefetchProject}
                    class="flex items-center gap-2.5 rounded-md px-2.5 py-2 hover:bg-muted"
                  >
                    <Avatar
                      size="sm"
                      name={item.name}
                      src={resolveStorageUrl(item.logo_url) || undefined}
                    />
                    <span class="truncate">{item.name}</span>
                    <Show when={item.id === props.project.id}>
                      <Check class="ml-auto size-4 text-accent" />
                    </Show>
                  </Link>
                );
              }}
            </For>
          </div>
        </>
      )}
    </Popover>
  );
}
