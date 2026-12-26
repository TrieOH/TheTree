import { workspaceLink } from "@/shared/lib/workspace-search";
import { Link, Outlet } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import {
  Button,
  Skeleton,
  StatusPage,
  buttonVariants,
} from "@trieoh/ui-solid";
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

  return (
    <Show
      when={!projectQuery().isError || currentProject()}
      fallback={
        <StatusPage
          icon={
            <Show when={isNotFound()} fallback={<AlertTriangle />}>
              <FolderLock />
            </Show>
          }
          title={
            isNotFound()
              ? "Project not found or no access"
              : "Could not load this project"
          }
          description={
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
          }
          actions={
            <>
              <Show when={!isNotFound()}>
                <Button onClick={() => void projectQuery().refetch()}>
                  <RefreshCw class="size-3.5" aria-hidden="true" />
                  Try again
                </Button>
              </Show>
              <Link
                {...workspaceLink(props.organizationId)}
                class={buttonVariants({
                  variant: isNotFound() ? "default" : "outline",
                })}
              >
                <ArrowLeft class="size-3.5" aria-hidden="true" />
                Back to projects
              </Link>
            </>
          }
        />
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
