import { Link, Outlet } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { Button, Skeleton } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import AlertTriangle from "~icons/lucide/alert-triangle";
import ArrowLeft from "~icons/lucide/arrow-left";
import FolderLock from "~icons/lucide/folder-lock";
import RefreshCw from "~icons/lucide/refresh-cw";
import { httpStatus } from "@/features/admin/shell/errors";
import { projectQueryOptions } from "../api";

export function ProjectLayout(props: {
  projectId: string;
  organizationId?: string;
}) {
  const projectQuery = useQuery(() =>
    projectQueryOptions(props.projectId, props.organizationId),
  );
  const currentProject = () => projectQuery().data;
  const isNotFound = () =>
    httpStatus(projectQuery().error) === 404 ||
    httpStatus(projectQuery().error) === 403;

  const backTarget = () =>
    props.organizationId
      ? {
          to: "/admin/$organizationID" as const,
          params: { organizationID: props.organizationId },
        }
      : { to: "/admin/projects" as const };

  return (
    <Show
      when={!projectQuery().isError || currentProject()}
      fallback={
        <div
          role="alert"
          class="mx-auto my-12 w-full max-w-md rounded-2xl border border-border bg-card p-8 text-center shadow-xs"
        >
          <span
            class={`mx-auto mb-4 flex size-12 items-center justify-center rounded-xl border border-border bg-background ${
              isNotFound() ? "text-muted-foreground" : "text-warning"
            }`}
          >
            <Show
              when={isNotFound()}
              fallback={<AlertTriangle class="size-5" aria-hidden="true" />}
            >
              <FolderLock class="size-5" aria-hidden="true" />
            </Show>
          </span>
          <h1 class="font-heading text-lg font-semibold tracking-tight">
            {isNotFound()
              ? "Project not found or no access"
              : "Could not load this project"}
          </h1>
          <p class="mt-1.5 text-xs leading-relaxed text-muted-foreground">
            <Show
              when={isNotFound()}
              fallback="Something went wrong while loading this project. Please try again."
            >
              We couldn&apos;t find project{" "}
              <code class="rounded bg-muted px-1.5 py-0.5 font-mono text-foreground">
                {props.projectId.slice(0, 8)}…{props.projectId.slice(-4)}
              </code>{" "}
              or you don&apos;t have permission to view it.
            </Show>
          </p>
          <div class="mt-6 flex flex-wrap items-center justify-center gap-2">
            <Link
              {...backTarget()}
              class="inline-flex h-9 items-center gap-1.5 rounded-lg border border-border bg-background px-3.5 text-sm font-medium text-foreground transition-colors hover:bg-muted"
            >
              <ArrowLeft class="size-3.5" aria-hidden="true" />
              Back to projects
            </Link>
            <Button
              variant="outline"
              onClick={() => void projectQuery().refetch()}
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
        fallback={<Skeleton class="h-44 w-full rounded-xl" />}
      >
        <Outlet />
      </Show>
    </Show>
  );
}
