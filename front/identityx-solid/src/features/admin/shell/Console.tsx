import type { Project } from "@trieoh/identityx-api/schemas";
import { ConsoleNav } from "./ConsoleNav";
import { TopBar } from "./TopBar";
import { Drawer, cn } from "@trieoh/ui-solid";
import { createSignal, Show, type ParentProps } from "solid-js";
import { Mark } from "@/features/home/Brand";

export type AdminShellState = {
  /** Section open inside a project. */
  activeId?: string;
  /** Set as soon as the address names a project, before it loads. */
  projectId?: string;
  project?: Project;
  projects?: Project[];
  /** The open project or organization is on its way, still without a name. */
  loading?: boolean;
  organization?: string;
  organizationId?: string;
};

export function Console(props: ParentProps<AdminShellState>) {
  const [mobile, setMobile] = createSignal(false);
  const openMenu = () => setMobile(true);

  return (
    <>
      <TopBar
        organizationId={props.organizationId}
        organization={props.organization}
        parentId={props.projectId && props.organizationId}
        title={props.projectId ? undefined : props.organization}
        loading={props.loading}
        project={props.project}
        projects={props.projects}
        onOpenMenu={props.projectId ? openMenu : undefined}
      />
      <div
        class={cn(
          "grid",
          props.projectId &&
            "md:grid-cols-[clamp(222px,18vw,254px)_minmax(0,1fr)]",
        )}
      >
        <Show when={props.projectId}>
          {(projectId) => (
            <div class="sticky top-15 hidden h-[calc(100dvh-3.75rem)] md:block">
              <ConsoleNav
                activeId={props.activeId}
                projectId={projectId()}
                project={props.project}
                organizationId={props.organizationId}
                onNavigate={() => setMobile(false)}
              />
            </div>
          )}
        </Show>
        <Show when={mobile() && props.projectId}>
          {(projectId) => (
          <Drawer
            open
            side="left"
            title={
              <span class="flex items-center gap-2.5">
                <Mark class="w-6 shrink-0" />
                <span class="truncate">
                  {props.project?.name ?? "Project"}
                </span>
              </span>
            }
            class="ix-drawer [&>header]:m-0 [&>header]:flex-none [&>header]:pt-[calc(8px+env(safe-area-inset-top))] [&>header]:pr-3 [&>header]:pb-2 [&>header]:pl-5 [&>header_h2]:min-w-0 [&>header_button]:size-11 [&>header_button]:flex-none flex w-75 flex-col overflow-hidden p-0 font-body text-foreground"
            onClose={() => setMobile(false)}
          >
            <ConsoleNav
              activeId={props.activeId}
              projectId={projectId()}
              project={props.project}
              organizationId={props.organizationId}
              drawer
              onNavigate={() => setMobile(false)}
            />
          </Drawer>
          )}
        </Show>
        <main
          id="main-content"
          class={cn(
            "min-w-0 pb-6 sm:pb-8",
            props.projectId &&
              "mx-auto w-full min-w-0 max-w-350 px-4 sm:px-7 xl:px-10 pt-6 sm:pt-8",
          )}
        >
          {props.children}
        </main>
      </div>
    </>
  );
}
