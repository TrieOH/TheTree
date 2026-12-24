import type { JSX } from "@solidjs/web";
import { createFileRoute, Link, Outlet } from "@tanstack/solid-router";
import { Schema, createSchema } from "@trieoh/front-core-solid";
import { cn } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import Inbox from "~icons/lucide/inbox";
import Users2 from "~icons/lucide/users-round";
import Workflow from "~icons/lucide/workflow";
import { LayoutContext } from "@/shared/lib/hooks/layout-context";

const formSearchSchema = createSchema(
  Schema.Struct({
    namespaceID: Schema.optional(Schema.String),
  }),
);

export const Route = createFileRoute("/admin/form/$formID")({
  validateSearch: formSearchSchema,
  component: FormLayout,
});

const tabs = [
  { label: "Steps", to: "/admin/form/$formID", icon: Workflow },
  { label: "Submissions", to: "/admin/form/$formID/submissions", icon: Inbox },
  { label: "Members", to: "/admin/form/$formID/members", icon: Users2 },
] as const;

function FormLayout() {
  const params = Route.useParams();
  const search = Route.useSearch();
  // Written by child pages while they set up (useLayoutHeader).
  const [headerSlot, setHeaderSlot] = createSignal<(() => JSX.Element) | null>(null, {
    ownedWrite: true,
  });

  return (
    <LayoutContext value={{ setHeader: (render) => setHeaderSlot(() => render) }}>
      <div class="flex flex-col h-full">
        {/* Page Header Slot: rendered only when a child page calls useLayoutHeader(). */}
        <Show when={headerSlot()}>
          {(render) => (
            <div class="border-b border-border/40 px-6 py-4 bg-background">{render()()}</div>
          )}
        </Show>

        {/* Tab Bar */}
        <div class="border-b border-border/60 bg-background/50 px-6 overflow-x-auto scrollbar-none">
          <div class="flex items-center gap-8 h-12 min-w-max">
            <For each={tabs}>
              {(tab) => (
                <Link
                  to={tab.to}
                  params={{ formID: params().formID }}
                  search={{ namespaceID: search().namespaceID }}
                  activeOptions={{ exact: true, includeSearch: false }}
                  class="relative h-full flex items-center gap-2 text-[10px] font-bold uppercase tracking-widest transition-colors group"
                >
                  {(state) => {
                    const Icon = tab.icon;
                    return (
                      <>
                        <Icon
                          class={cn(
                            "size-3.5 transition-colors",
                            state.isActive
                              ? "text-primary"
                              : "text-muted-foreground group-hover:text-foreground",
                          )}
                        />
                        <span
                          class={cn(
                            "transition-colors whitespace-nowrap",
                            state.isActive
                              ? "text-foreground"
                              : "text-muted-foreground group-hover:text-foreground",
                          )}
                        >
                          {tab.label}
                        </span>
                        <Show when={state.isActive}>
                          <div class="absolute bottom-0 left-0 right-0 h-0.5 bg-primary" />
                        </Show>
                      </>
                    );
                  }}
                </Link>
              )}
            </For>
          </div>
        </div>

        {/* Page Content */}
        <div class="flex-1 p-6">
          <Outlet />
        </div>
      </div>
    </LayoutContext>
  );
}
