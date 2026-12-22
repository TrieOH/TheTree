import { useLocation, useParams, useSearch } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import type { Project } from "@trieoh/identityx-api/schemas";
import { createMemo, type ParentProps } from "solid-js";
import { organizationsQueryOptions } from "@/features/organizations/api";
import {
  projectQueryOptions,
  scopedProjectsQueryOptions,
} from "@/features/projects/api";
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
  const projectQuery = useQuery(() => ({
    ...projectQueryOptions(params().projectID ?? "", search().org),
    enabled: Boolean(params().projectID),
  }));
  const resolvedOrgId = () =>
    search().org ?? projectQuery().data?.organization_id ?? undefined;
  const projects = useQuery(() => ({
    ...scopedProjectsQueryOptions(resolvedOrgId()),
    enabled: Boolean(params().projectID),
  }));
  const state = createMemo<AdminShellState>(() => {
    const { projectID, organizationID } = params();
    if (projectID) {
      const orgId = resolvedOrgId();
      const orgName = organizations().data?.find(
        (item) => item.id === orgId,
      )?.name;
      const section = location().pathname.split("/")[4];
      return {
        activeId: section || "actors",
        project: projectQuery().data,
        projects: projects().data,
        organizationId: orgId,
        organization: orgName,
      };
    }
    const organizationId = organizationID;
    const organization = organizations().data?.find(
      (item) => item.id === organizationId,
    )?.name;
    const pathname = location().pathname.replace(/\/$/, "");
    return {
      activeId:
        pathname === "/admin/introspect"
          ? "introspect"
          : organizationId || pathname === "/admin/projects"
            ? "projects"
            : "organizations",
      organizationId,
      organization,
    };
  });
  return <Console {...state()}>{props.children}</Console>;
}
