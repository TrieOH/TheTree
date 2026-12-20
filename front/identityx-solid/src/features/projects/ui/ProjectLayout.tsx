import { Link, Outlet } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { Button } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import AlertTriangle from "~icons/lucide/alert-triangle";
import ArrowLeft from "~icons/lucide/arrow-left";
import FolderLock from "~icons/lucide/folder-lock";
import RefreshCw from "~icons/lucide/refresh-cw";
import { httpStatus } from "@/features/admin/shell/errors";
import { scopedProjectsQueryOptions } from "../api";

export function ProjectLayout(props: {
  projectId: string;
  organizationId?: string;
}) {
  const projectsQuery = useQuery(() =>
    scopedProjectsQueryOptions(props.organizationId),
  );
  const currentProject = () =>
    projectsQuery().data?.find((item) => item.id === props.projectId);
  const unavailable = () => projectsQuery().isSuccess && !currentProject();

  const backTarget = () =>
    props.organizationId
      ? {
          to: "/admin/$organizationID" as const,
          params: { organizationID: props.organizationId },
        }
      : { to: "/admin/projects" as const };

  return (
    <Show
      when={!projectsQuery().isError || projectsQuery().data}
      fallback={
        <div
          role="alert"
          class="mx-auto my-12 w-full max-w-md rounded-2xl border border-border bg-card p-8 text-center shadow-xs"
        >
          <span class="mx-auto mb-4 flex size-12 items-center justify-center rounded-xl border border-border bg-background text-warning">
            <AlertTriangle class="size-5" aria-hidden="true" />
          </span>
          <h1 class="font-heading text-lg font-semibold tracking-tight">
            {httpStatus(projectsQuery().error) === 404
              ? "Project not found"
              : "Could not load this project"}
          </h1>
          <p class="mt-1.5 text-xs leading-relaxed text-muted-foreground">
            {httpStatus(projectsQuery().error) === 404
              ? "This project doesn’t exist or you don’t have permission to access it."
              : "Something went wrong while loading this project. Please try again."}
          </p>
          <div class="mt-6 flex flex-wrap items-center justify-center gap-2">
            <Link
              {...backTarget()}
              class="inline-flex h-8 items-center gap-1.5 rounded-md border border-border bg-background px-3 text-xs font-medium text-foreground transition-colors hover:bg-muted"
            >
              <ArrowLeft class="size-3.5" aria-hidden="true" />
              Back to projects
            </Link>
            <Button
              size="sm"
              variant="outline"
              onClick={() => void projectsQuery().refetch()}
            >
              <RefreshCw class="size-3.5" aria-hidden="true" />
              Try again
            </Button>
          </div>
        </div>
      }
    >
      <Show
        when={currentProject()}
        fallback={
          <Show when={unavailable()}>
            <div
              role="alert"
              class="mx-auto my-12 w-full max-w-md rounded-2xl border border-border bg-card p-8 text-center shadow-xs"
            >
              <span class="mx-auto mb-4 flex size-12 items-center justify-center rounded-xl border border-border bg-background text-muted-foreground">
                <FolderLock class="size-5" aria-hidden="true" />
              </span>
              <h1 class="font-heading text-lg font-semibold tracking-tight">
                Project not found or no access
              </h1>
              <p class="mt-1.5 text-xs leading-relaxed text-muted-foreground">
                We couldn&apos;t find project{" "}
                <code class="rounded bg-muted px-1.5 py-0.5 font-mono text-foreground">
                  {props.projectId.slice(0, 8)}…{props.projectId.slice(-4)}
                </code>{" "}
                in this workspace, or you don&apos;t have permission to view it.
              </p>
              <div class="mt-6 flex flex-wrap items-center justify-center gap-2">
                <Link
                  {...backTarget()}
                  class="inline-flex h-8 items-center gap-1.5 rounded-md border border-border bg-background px-3 text-xs font-medium text-foreground transition-colors hover:bg-muted"
                >
                  <ArrowLeft class="size-3.5" aria-hidden="true" />
                  Back to projects
                </Link>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => void projectsQuery().refetch()}
                >
                  <RefreshCw class="size-3.5" aria-hidden="true" />
                  Try again
                </Button>
              </div>
            </div>
          </Show>
        }
      >
        <Outlet />
      </Show>
    </Show>
  );
}
