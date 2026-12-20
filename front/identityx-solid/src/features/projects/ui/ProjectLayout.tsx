import { Outlet } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { httpStatus } from "@/features/admin/shell/errors";
import { Button } from "@trieoh/ui-solid";
import { Show } from "solid-js";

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

  return (
    <Show
      when={!projectsQuery().isError || projectsQuery().data}
      fallback={
        <div role="alert">
          {httpStatus(projectsQuery().error) === 404
            ? "Project not found or no access."
            : "Could not load this project."}{" "}
          <Button
            variant="outline"
            onClick={() => void projectsQuery().refetch()}
          >
            Try again
          </Button>
        </div>
      }
    >
      <Show
        when={currentProject()}
        fallback={
          <Show when={unavailable()}>
            <div role="alert">Project not found or no access.</div>
          </Show>
        }
      >
        <Outlet />
      </Show>
    </Show>
  );
}
