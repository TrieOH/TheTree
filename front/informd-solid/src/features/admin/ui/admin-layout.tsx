import type { JSX } from "@solidjs/web";
import { Link } from "@tanstack/solid-router";
import { Button, cn } from "@trieoh/ui-solid";
import { createSignal, For, Show, type ParentProps } from "solid-js";
import ChevronLeft from "~icons/lucide/chevron-left";
import ChevronRight from "~icons/lucide/chevron-right";
import CircleUserRound from "~icons/lucide/circle-user-round";
import FileText from "~icons/lucide/file-text";
import FolderKanban from "~icons/lucide/folder-kanban";
import LogOut from "~icons/lucide/log-out";
import { useAuthActions } from "@/features/auths/hooks/use-auth-actions";
import { Breadcrumb } from "@/shared/ui/breadcrumb";

type NavIcon = (props: { class?: string }) => JSX.Element;

const navItems: { to: "/admin" | "/admin/form" | "/admin/account"; icon: NavIcon; label: string }[] = [
  { to: "/admin", icon: FolderKanban, label: "Namespaces" },
  { to: "/admin/form", icon: FileText, label: "Forms" },
  { to: "/admin/account", icon: CircleUserRound, label: "Account" },
  // { to: "/admin/keys", icon: KeySquare, label: "API Keys" },
];

export function AdminLayout(props: ParentProps) {
  const { handleLogout } = useAuthActions();
  const [isCollapsed, setIsCollapsed] = createSignal(false);

  return (
    <div class="flex min-h-screen bg-background font-sans selection:bg-primary/10">
      {/* Desktop Sidebar Navigation */}
      <aside
        class={cn(
          "hidden lg:flex flex-col border-r border-border/60 sticky top-0 h-screen shrink-0 bg-background z-20",
          "transition-[width] duration-300 ease-in-out motion-reduce:transition-none",
          isCollapsed() ? "w-15" : "w-50",
        )}
      >
        <div class="p-4 flex items-center justify-between h-16 border-b border-border/60">
          <Show when={!isCollapsed()}>
            <span class="text-xs font-bold truncate uppercase tracking-[0.3em] text-primary">
              Informd
            </span>
          </Show>
          <Button
            variant="ghost"
            size="icon"
            aria-label={isCollapsed() ? "Expand sidebar" : "Collapse sidebar"}
            onClick={() => setIsCollapsed(!isCollapsed())}
            class={cn("hover:bg-transparent", isCollapsed() ? "mx-auto" : "ml-auto")}
          >
            <Show when={isCollapsed()} fallback={<ChevronLeft class="w-4 h-4" />}>
              <ChevronRight class="w-4 h-4" />
            </Show>
          </Button>
        </div>

        <nav class="flex-1 py-4 flex flex-col">
          <For each={navItems}>
            {(item) => (
              <Link
                to={item.to}
                activeOptions={{ exact: true, includeSearch: false }}
                class="flex items-center gap-3 px-4 py-4 text-[10px] font-bold uppercase tracking-[0.2em] transition-colors relative group"
              >
                {(state) => {
                  const Icon = item.icon;
                  return (
                    <>
                      <Icon
                        class={cn(
                          "w-4 h-4 shrink-0 transition-colors duration-300",
                          isCollapsed() && "mx-auto",
                          state.isActive
                            ? "text-primary"
                            : "text-muted-foreground group-hover:text-foreground",
                        )}
                      />
                      <Show when={!isCollapsed()}>
                        <span
                          class={cn(
                            "transition-colors duration-300 truncate",
                            state.isActive
                              ? "text-foreground"
                              : "text-muted-foreground group-hover:text-foreground",
                          )}
                        >
                          {item.label}
                        </span>
                      </Show>
                      {/* Desktop Indicator (Right) */}
                      <div
                        class={cn(
                          "absolute -right-px transition-all duration-300 ease-in-out bg-primary w-0.5",
                          state.isActive
                            ? "top-2 bottom-2 opacity-100"
                            : "top-1/2 bottom-1/2 opacity-0",
                        )}
                      />
                    </>
                  );
                }}
              </Link>
            )}
          </For>

          <button
            type="button"
            onClick={() => void handleLogout()}
            class="mt-auto flex items-center gap-3 px-4 py-4 text-[10px] font-bold uppercase tracking-[0.2em] transition-colors relative group text-muted-foreground hover:text-destructive cursor-pointer"
          >
            <LogOut
              class={cn("w-4 h-4 shrink-0 transition-colors duration-300", isCollapsed() && "mx-auto")}
            />
            <Show when={!isCollapsed()}>
              <span class="truncate">Logout</span>
            </Show>
          </button>
        </nav>
      </aside>

      {/* Main Content Area */}
      <div class="flex-1 min-w-0 w-full pb-24 lg:pb-0">
        <div class="sticky top-0 z-10">
          <Breadcrumb />
        </div>
        <main id="main-content">{props.children}</main>
      </div>

      {/* Mobile Bottom Navigation */}
      <nav class="lg:hidden! fixed bottom-0 left-0 right-0 z-40 flex h-16 items-center justify-around border-t border-border bg-background/95 backdrop-blur-md px-4">
        <For each={navItems}>
          {(item) => (
            <Link
              to={item.to}
              activeOptions={{ exact: true, includeSearch: false }}
              class="flex flex-col items-center gap-1 px-3 relative h-full justify-center group"
            >
              {(state) => {
                const Icon = item.icon;
                return (
                  <>
                    <Icon
                      class={cn(
                        "w-5 h-5 transition-colors",
                        state.isActive
                          ? "text-primary"
                          : "text-muted-foreground group-hover:text-foreground",
                      )}
                    />
                    <span
                      class={cn(
                        "text-[9px] font-bold uppercase tracking-tighter transition-colors truncate",
                        state.isActive
                          ? "text-primary"
                          : "text-muted-foreground group-hover:text-foreground",
                      )}
                    >
                      {item.label}
                    </span>
                    {/* Mobile Indicator (Top of the bar) */}
                    <div
                      class={cn(
                        "absolute top-0 left-1/2 -translate-x-1/2 w-10 h-1 bg-primary rounded-b-full transition-all duration-300 ease-in-out",
                        state.isActive ? "opacity-100 scale-x-100" : "opacity-0 scale-x-0",
                      )}
                    />
                  </>
                );
              }}
            </Link>
          )}
        </For>
        <button
          type="button"
          onClick={() => void handleLogout()}
          class="flex flex-col items-center gap-1 px-3 justify-center group cursor-pointer"
        >
          <LogOut class="w-5 h-5 text-muted-foreground group-hover:text-destructive transition-colors" />
          <span class="text-[9px] truncate font-bold uppercase tracking-tighter text-muted-foreground group-hover:text-destructive transition-colors">
            Logout
          </span>
        </button>
      </nav>
    </div>
  );
}
