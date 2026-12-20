import { Link } from "@tanstack/solid-router";
import { CopyButton, Sidebar, cn } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import ArrowLeft from "~icons/lucide/arrow-left";
import Layers from "~icons/lucide/layers";
import { getProject } from "@trieoh/identityx-api";
import { projectApiKeysQueryOptions } from "@/features/api-keys/api";
import { projectEmailTemplatesQueryOptions } from "@/features/emails/api";
import { projectOAuthProvidersQueryOptions } from "@/features/oauth/api";
import { projectProfileSchemaQueryOptions } from "@/features/profiles/api/schema";
import {
  projectActorsQueryOptions,
  projectKeys,
  projectMembersQueryOptions,
} from "@/features/projects/api";
import { projectItems, projectSections } from "@/features/projects/navigation";
import { projectTosQueryOptions } from "@/features/tos/api";
import { appQueryClient } from "@/shared/lib/query-client";
import type { AdminShellState } from "./AdminShell";

function prefetchProjectSection(projectId: string, sectionId: string) {
  const noop = () => {};
  switch (sectionId) {
    case "actors":
      void appQueryClient
        .query(projectActorsQueryOptions(projectId))
        .catch(noop);
      break;
    case "members":
      void appQueryClient
        .query(projectMembersQueryOptions(projectId))
        .catch(noop);
      break;
    case "api-keys":
      void appQueryClient
        .query(projectApiKeysQueryOptions(projectId))
        .catch(noop);
      break;
    case "oauth":
      void appQueryClient
        .query(projectOAuthProvidersQueryOptions(projectId))
        .catch(noop);
      break;
    case "profiles":
      void appQueryClient
        .query(projectProfileSchemaQueryOptions(projectId))
        .catch(noop);
      break;
    case "emails":
      void appQueryClient
        .query(projectEmailTemplatesQueryOptions(projectId))
        .catch(noop);
      break;
    case "tos":
      void appQueryClient.query(projectTosQueryOptions(projectId)).catch(noop);
      break;
    case "settings":
      void appQueryClient
        .query({
          queryKey: projectKeys.detail(projectId),
          queryFn: async () => {
            const r = await getProject(projectId);
            if (r.status !== 200) throw r;
            return r.data;
          },
        })
        .catch(noop);
      break;
  }
}

const workspaceItems = [{ id: "projects", label: "Projects", icon: Layers }];

const workspaceSections = [{ title: "Workspace", items: workspaceItems }];

export function ConsoleNav(
  props: AdminShellState & {
    drawer?: boolean;
    onNavigate: () => void;
  },
) {
  return (
    <Sidebar
      title="Workspace"
      ariaLabel={props.project ? "Project navigation" : "Workspace navigation"}
      sections={props.project ? projectSections : workspaceSections}
      activeId={props.activeId}
      onCollapsedChange={props.onNavigate}
      class={cn(
        "w-full [&>header]:hidden [&_nav]:space-y-4 [&_nav]:px-3 [&_nav]:py-3 [&>div]:pb-0 [&_nav_h2]:mb-2 [&_nav_h2]:font-semibold [&_nav_h2]:tracking-widest [&_nav_h2]:uppercase [&_nav>div+div]:border-t [&_nav>div+div]:border-border [&_nav>div+div]:pt-4",
        props.drawer
          ? "h-auto flex-1 [&_nav]:space-y-2 [&_nav]:py-0 [&_nav_h2]:mb-1 [&_nav>div+div]:pt-2 [&_nav_a]:min-h-10 overflow-y-auto overscroll-contain border-0 bg-transparent [&_nav]:flex-none [&_nav]:overflow-visible [&_footer]:mt-auto [&_footer]:pb-[max(8px,env(safe-area-inset-bottom))]"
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
            : props.organizationId
              ? {
                  to: "/admin/$organizationID" as const,
                  params: { organizationID: props.organizationId },
                }
              : { to: "/admin/projects" as const };
        };
        const prefetch = () => {
          if (props.project) {
            prefetchProjectSection(props.project.id, item().id);
          }
        };
        return (
          <Link
            {...target()}
            aria-current={p["aria-current"]}
            onClick={props.onNavigate}
            onMouseEnter={prefetch}
            onFocus={prefetch}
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
            onClick={props.onNavigate}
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
            <div class="border-t border-border/70 px-3 py-2 text-xs text-muted-foreground">
              <div class="flex items-center justify-between gap-2">
                <span class="shrink-0">ID</span>
                <span
                  class="min-w-0 truncate font-mono text-foreground/80"
                  title={project().id}
                >
                  {project().id.length > 15
                    ? `${project().id.slice(0, 8)}…${project().id.slice(-4)}`
                    : project().id}
                </span>
                <CopyButton
                  text={project().id}
                  label="Copy project ID"
                  copiedLabel="Copied"
                />
              </div>
              <Show when={project().domain}>
                <div class="mt-1 flex items-center justify-between gap-2">
                  <span class="min-w-0 truncate" title={project().domain ?? ""}>
                    {project().domain}
                  </span>
                  <span
                    class="inline-flex shrink-0 items-center gap-1 text-xs"
                    title={
                      project().domain_verified_at
                        ? "Domain verified"
                        : "Domain unverified"
                    }
                  >
                    <span
                      class={cn(
                        "size-1.5 rounded-full",
                        project().domain_verified_at
                          ? "bg-success"
                          : "bg-warning",
                      )}
                      aria-hidden="true"
                    />
                    {project().domain_verified_at ? "Verified" : "Unverified"}
                  </span>
                </div>
              </Show>
            </div>
          )}
        </Show>
      }
    />
  );
}
