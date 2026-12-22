import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { Inbox } from "./Inbox";
import { Link } from "@tanstack/solid-router";
import type { AdminShellState } from "./AdminShell";
import { Account } from "./Account";
import { ConsoleNav } from "./ConsoleNav";
import { Avatar, Button, Drawer, Popover, cn } from "@trieoh/ui-solid";
import { createSignal, For, Show, type ParentProps } from "solid-js";
import Layers from "~icons/lucide/layers";
import Menu from "~icons/lucide/menu";
import ChevronDown from "~icons/lucide/chevron-down";
import Check from "~icons/lucide/check";
import { Mark } from "@/features/home/Brand";
import { projectActorsQueryOptions } from "@/features/projects/api";
import { ThemeToggle } from "@/shared/ui/ThemeToggle";
import { appQueryClient } from "@/shared/lib/query-client";

export function Console(props: ParentProps<AdminShellState>) {
  const [mobile, setMobile] = createSignal(false);

  return (
    <>
      <header class="sticky top-0 z-20 flex h-15 items-center gap-2 border-b border-border bg-card px-3 font-[550] sm:gap-3 sm:px-6">
        <Button
          class="md:hidden"
          variant="ghost"
          size="icon"
          aria-label="Open navigation"
          onClick={() => setMobile(true)}
        >
          <Menu class="size-5" />
        </Button>
        <Link
          to="/"
          aria-label="IdentityX home"
          class={cn((props.project || props.organization) && "max-sm:hidden")}
        >
          <Mark class="w-6" />
        </Link>
        <span
          class={cn(
            "text-muted-foreground",
            (props.project || props.organization) && "max-sm:hidden",
          )}
        >
          /
        </span>
        <Link
          {...(props.organizationId
            ? {
                to: "/admin/$organizationID" as const,
                params: { organizationID: props.organizationId },
              }
            : { to: "/admin/projects" as const })}
          class={cn(
            "min-w-0 truncate hover:text-accent",
            (props.project || props.organization) && "max-sm:hidden",
          )}
        >
          Workspace
        </Link>
        <Show when={props.project || props.organization}>
          <span class="text-muted-foreground max-sm:hidden">/</span>
          <Show
            when={props.project}
            fallback={<span class="truncate">{props.organization}</span>}
          >
            {(project) => (
              <Popover
                align="start"
                width={266}
                ariaLabel="Switch project"
                class="p-1.5 font-body text-sm"
                trigger={(trigger) => (
                  <button
                    {...trigger}
                    class="flex h-9 min-w-0 items-center gap-2 rounded-lg px-1.5 hover:bg-foreground/5 aria-expanded:bg-muted sm:px-2.5"
                    aria-label={"Switch project, " + project().name}
                  >
                    <Layers class="size-4 shrink-0 text-accent" />
                    <span class="truncate max-[380px]:hidden">
                      {project().name}
                    </span>
                    <ChevronDown class="size-3.5 shrink-0 text-muted-foreground" />
                  </button>
                )}
              >
                {(close) => (
                  <>
                    <p class="px-2.5 py-2 text-xs text-muted-foreground">
                      Your projects
                    </p>
                    <div class="max-h-64 overflow-auto">
                      <For keyed each={props.projects ?? []}>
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
                              <Show when={item.id === project().id}>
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
            )}
          </Show>
        </Show>
        <div class="ml-auto flex shrink-0 items-center gap-1 sm:gap-3">
          <Inbox />
          <ThemeToggle label="Toggle color theme" />
          <Account
            organizationId={props.organizationId}
            organization={props.organization}
          />
        </div>
      </header>
      <div class="grid md:grid-cols-[clamp(222px,18vw,254px)_minmax(0,1fr)]">
        <div class="sticky top-15 hidden h-[calc(100dvh-3.75rem)] md:block">
          <ConsoleNav
            activeId={props.activeId}
            project={props.project}
            projects={props.projects}
            organization={props.organization}
            organizationId={props.organizationId}
            onNavigate={() => setMobile(false)}
          />
        </div>
        <Show when={mobile()}>
          <Drawer
            open
            side="left"
            title={
              <span class="flex items-center gap-2.5">
                <Mark class="w-6 shrink-0" />
                <span class="truncate">
                  {props.project?.name ?? props.organization ?? "IdentityX"}
                </span>
              </span>
            }
            class="ix-drawer [&>header]:m-0 [&>header]:flex-none [&>header]:pt-[calc(8px+env(safe-area-inset-top))] [&>header]:pr-3 [&>header]:pb-2 [&>header]:pl-5 [&>header_h2]:min-w-0 [&>header_button]:size-11 [&>header_button]:flex-none flex w-75 flex-col overflow-hidden p-0 font-body text-foreground"
            onClose={() => setMobile(false)}
          >
            <ConsoleNav
              activeId={props.activeId}
              project={props.project}
              projects={props.projects}
              organization={props.organization}
              organizationId={props.organizationId}
              drawer
              onNavigate={() => setMobile(false)}
            />
          </Drawer>
        </Show>
        <main
          id="main-content"
          class={cn(
            "min-w-0 pb-6 sm:pb-8",
            props.project &&
              "mx-auto w-full min-w-0 max-w-350 px-4 sm:px-7 xl:px-10 pt-6 sm:pt-8",
          )}
        >
          {props.children}
        </main>
      </div>
    </>
  );
}
