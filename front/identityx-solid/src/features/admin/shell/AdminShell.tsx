import { useLocation, useParams, useSearch } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import type { Project } from "@trieoh/identityx-api/schemas";
import { createMemo, type ParentProps } from "solid-js";
import { organizationsQueryOptions } from "@/features/organizations/api";
import { scopedProjectsQueryOptions } from "@/features/projects/api";
import { Console } from "./Console";

export type AdminShellState = {
  activeId: string;
  project?: Project;
  projects?: Project[];
  organization?: string;
  organizationId?: string;
};

export function AdminShell(props: ParentProps) {
  const params = useParams({ strict: false });
  const search = useSearch({ strict: false });
  const location = useLocation();
  const organizations = useQuery(() => organizationsQueryOptions());
  const projects = useQuery(() => ({
    ...scopedProjectsQueryOptions(search().org),
    enabled: !!params().projectID,
  }));
  const state = createMemo<AdminShellState>(() => {
    const { projectID, organizationID } = params();
    const organizationId = projectID ? search().org : organizationID;
    const organization = organizations().data?.find(
      (item) => item.id === organizationId,
    )?.name;
    if (projectID) {
      const items = projects().data;
      const section = location().pathname.split("/")[4];
      return {
        activeId: section || "actors",
        project: items?.find((item) => item.id === projectID),
        projects: items,
        organizationId,
        organization,
      };
    }
    return {
      activeId:
        organizationId ||
        location().pathname.replace(/\/$/, "") === "/admin/projects"
          ? "projects"
          : "organizations",
      organizationId,
      organization,
    };
  });
  return <Console {...state()}>{props.children}</Console>;
}
