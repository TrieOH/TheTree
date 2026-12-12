import { Link } from "@tanstack/solid-router";
import { Account } from "./Account";
import { Button, Drawer, Sidebar, cn } from "@trieoh/ui-solid";
import { createSignal, Show, type ParentProps } from "solid-js";
import Building from "~icons/lucide/building-2";
import Layers from "~icons/lucide/layers";
import Menu from "~icons/lucide/menu";
import { Mark } from "@/features/home/Brand";
import { ThemeToggle } from "@/features/ThemeToggle";

const workspaceItems = [
  { id: "organizations", label: "Organizations", icon: Building },
  { id: "projects", label: "Projects", icon: Layers },
];
export function Console(
  props: ParentProps<{
    activeId: string;
    organization?: string;
  }>,
) {
  const [mobile, setMobile] = createSignal(false);
  const workspaceSections = [{ title: "Workspace", items: workspaceItems }];
  function Navigation(options: { drawer?: boolean }) {
    return (
      <Sidebar
        title="Workspace"
        ariaLabel="Workspace navigation"
        sections={workspaceSections}
        activeId={props.activeId}
        onCollapsedChange={() => setMobile(false)}
        class={cn(
          "w-full [&>header]:hidden [&_nav]:space-y-6 [&_nav]:px-3 [&_nav]:py-5 [&_nav_h2]:mb-2 [&_nav_h2]:font-semibold [&_nav_h2]:tracking-widest [&_nav_h2]:uppercase [&_nav>div+div]:border-t [&_nav>div+div]:border-border [&_nav>div+div]:pt-5",
          options.drawer
            ? "h-auto flex-1 overflow-y-auto overscroll-contain border-0 bg-transparent [&_nav]:flex-none [&_nav]:overflow-visible [&_footer]:mt-auto [&_footer]:pb-[max(8px,env(safe-area-inset-bottom))]"
            : "border-border bg-card",
        )}
        renderItem={(item, p) => {
          return (
            <Link
              to={item().id === "projects" ? "/admin/projects" : "/admin"}
              onClick={() => setMobile(false)}
              class={cn(
                p.class,
                "mb-1 min-h-11 gap-3 rounded-lg px-4 text-sm font-medium transition-colors [&_svg]:size-4.5 hover:bg-foreground/5",
                p["aria-current"] &&
                  "bg-foreground/6 font-semibold text-foreground ring-1 ring-inset ring-border hover:bg-foreground/8 [&>svg]:text-accent [&>span[aria-hidden=true]]:hidden",
              )}
              activeOptions={{ exact: true }}
            >
              {p.children}
            </Link>
          );
        }}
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
          to="/admin"
          class={cn("hover:text-accent", props.organization && "max-sm:hidden")}
        >
          Workspace
        </Link>
        <Show when={props.organization}>
          <span class="text-muted-foreground max-sm:hidden">/</span>
          <span class="truncate">{props.organization}</span>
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
                  {props.organization ?? "IdentityX"}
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
