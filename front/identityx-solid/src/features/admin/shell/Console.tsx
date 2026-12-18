import { Link } from "@tanstack/solid-router";
import { projectItems, projectSections } from "@/features/projects/navigation";
import type { AdminShellState } from "./AdminShell";
import { Account } from "./Account";
import {
  Avatar,
  Button,
  CopyButton,
  Drawer,
  Popover,
  Sidebar,
  cn,
} from "@trieoh/ui-solid";
import { createSignal, For, Show, type ParentProps } from "solid-js";
import Building from "~icons/lucide/building-2";
import Layers from "~icons/lucide/layers";
import Menu from "~icons/lucide/menu";
import ChevronDown from "~icons/lucide/chevron-down";
import Check from "~icons/lucide/check";

import ArrowLeft from "~icons/lucide/arrow-left";
import { Mark } from "@/features/home/Brand";
import { ThemeToggle } from "@/features/ThemeToggle";

const workspaceItems = [
  { id: "organizations", label: "Organizations", icon: Building },
  { id: "projects", label: "Projects", icon: Layers },
];

const workspaceSections = [{ title: "Workspace", items: workspaceItems }];

export function Console(props: ParentProps<AdminShellState>) {
  const [mobile, setMobile] = createSignal(false);

  function Navigation(options: { drawer?: boolean }) {
    return (
      <Sidebar
        title="Workspace"
        ariaLabel={
          props.project ? "Project navigation" : "Workspace navigation"
        }
        sections={props.project ? projectSections : workspaceSections}
        activeId={props.activeId}
        onCollapsedChange={() => setMobile(false)}
        class={cn(
          "w-full [&>header]:hidden [&_nav]:space-y-4 [&_nav]:px-3 [&_nav]:py-3 [&>div]:pb-0 [&_nav_h2]:mb-2 [&_nav_h2]:font-semibold [&_nav_h2]:tracking-widest [&_nav_h2]:uppercase [&_nav>div+div]:border-t [&_nav>div+div]:border-border [&_nav>div+div]:pt-4",
          options.drawer
            ? "h-auto flex-1 overflow-y-auto overscroll-contain border-0 bg-transparent [&_nav]:flex-none [&_nav]:overflow-visible [&_footer]:mt-auto [&_footer]:pb-[max(8px,env(safe-area-inset-bottom))]"
            : "border-border bg-card",
        )}
        renderItem={(item, p) => {
          const target = () => {
            const current = item();
            const navItem = projectItems.find((entry) => entry.id === current.id);
            return props.project && navItem
              ? {
                  to: navItem.to,
                  search: { org: props.organizationId },
                  params: { projectID: props.project.id },
                }
              : {
                  to:
                    current.id === "projects"
                      ? ("/admin/projects" as const)
                      : ("/admin" as const),
                };
          };
          return (
            <Link
              {...target()}
              aria-current={p["aria-current"]}
              onClick={() => setMobile(false)}
              class={cn(
                p.class,
                "mb-1 min-h-11 gap-3 rounded-lg px-4 text-sm font-medium transition-colors [&_svg]:size-4.5 hover:bg-foreground/5",
                p["aria-current"] &&
                  "bg-accent/10 font-semibold text-foreground hover:bg-accent/15 [&>svg]:text-accent [&>span[aria-hidden=true]]:hidden",
              )}
              activeOptions={{ exact: true }}
            >
              {p.children}
            </Link>
          );
        }}
        action={
          <Show when={props.project}>
            <Link
              {...(props.organizationId
                ? {
                    to: "/admin/$organizationID" as const,
                    params: { organizationID: props.organizationId },
                  }
                : { to: "/admin/projects" as const })}
              onClick={() => setMobile(false)}
              class="flex h-10 items-center gap-2 rounded-lg px-3 text-sm font-medium text-muted-foreground hover:bg-foreground/5 hover:text-foreground"
            >
              <ArrowLeft class="size-4" />
              {props.organizationId ? "Organization projects" : "All projects"}
            </Link>
          </Show>
        }
        footer={
          <Show when={props.project}>
            {(project) => (
              <div class="px-1 pb-2">
                <div
                  class={cn(
                    "text-xs text-muted-foreground",
                    options.drawer
                      ? "mb-2 border-t border-border px-2 pt-2"
                      : "mt-2 mb-3 rounded-lg border border-border bg-background/60 px-3 py-2.5",
                  )}
                >
                  <div class="flex items-center justify-between">
                    <span class="shrink-0">Project ID</span>
                    <Show when={options.drawer}>
                      <span
                        class="mx-2 truncate font-mono text-foreground"
                        title={project().id}
                      >
                        {project().id.length > 15
                          ? project().id.slice(0, 8) +
                            "…" +
                            project().id.slice(-4)
                          : project().id}
                      </span>
                    </Show>
                    <CopyButton
                      text={project().id}
                      label="Copy project ID"
                      copiedLabel="Copied"
                    />
                  </div>
                  <Show when={!options.drawer}>
                    <p
                      class="break-all font-mono text-[11px] leading-relaxed text-foreground"
                      title={project().id}
                    >
                      {project().id}
                    </p>
                  </Show>
                  <Show when={project().domain}>
                    <div
                      class={
                        options.drawer
                          ? "mt-1 flex items-center justify-between gap-2"
                          : ""
                      }
                    >
                      <p
                        class={
                          options.drawer
                            ? "truncate"
                            : "mt-3 truncate border-t border-border pt-3"
                        }
                      >
                        {project().domain}
                      </p>
                      <p class={options.drawer ? "shrink-0" : "mt-1"}>
                        {project().domain_verified_at
                          ? "Verified"
                          : "Unverified"}
                      </p>
                    </div>
                  </Show>
                </div>
              </div>
            )}
          </Show>
        }
      />
    );
  }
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
        <Link to="/" aria-label="IdentityX home">
          <Mark class="w-6" />
        </Link>
        <span class="text-muted-foreground">/</span>
        <Link
          to={props.project ? "/admin/projects" : "/admin"}
          class={cn(
            "hover:text-accent",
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
                    <span class="truncate">{project().name}</span>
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
                        {(item) => (
                          <Link
                            to="/admin/projects/$projectID"
                            params={{ projectID: item.id }}
                            search={{ org: props.organizationId }}
                            onClick={() => close()}
                            class="flex items-center gap-2.5 rounded-md px-2.5 py-2 hover:bg-muted"
                          >
                            <Avatar size="sm" name={item.name} />
                            <span class="truncate">{item.name}</span>
                            <Show when={item.id === project().id}>
                              <Check class="ml-auto size-4 text-accent" />
                            </Show>
                          </Link>
                        )}
                      </For>
                    </div>
                  </>
                )}
              </Popover>
            )}
          </Show>
        </Show>
        <div class="ml-auto flex shrink-0 items-center gap-1 sm:gap-3">
          <ThemeToggle label="Toggle color theme" />
          <Account />
        </div>
      </header>
      <div class="grid md:grid-cols-[clamp(222px,18vw,254px)_minmax(0,1fr)]">
        <div class="sticky top-15 hidden h-[calc(100dvh-3.75rem)] md:block">
          <Navigation />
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
            <Navigation drawer />
          </Drawer>
        </Show>
        <main
          id="main-content"
          class={cn(
            "min-w-0 pb-6 sm:pb-8",
            !workspaceItems.some((item) => item.id === props.activeId) &&
              "mx-auto w-full min-w-0 max-w-350 px-4 sm:px-7 xl:px-10 pt-6 sm:pt-8",
          )}
        >
          {props.children}
        </main>
      </div>
    </>
  );
}
