import {
  useLocation,
  useParams,
  useRouter,
  useSearch,
} from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import type { Project } from "@trieoh/identityx-api/schemas";
import { createMemo, onSettled, type ParentProps } from "solid-js";
import { organizationsQueryOptions } from "@/features/organizations/api";
import {
  projectQueryOptions,
  scopedProjectsQueryOptions,
} from "@/features/projects/api";
import { Console } from "./Console";
import { preloadConsolePages } from "./preload-pages";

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

export function AdminShell(props: ParentProps) {
  const router = useRouter();
  onSettled(() => preloadConsolePages(router));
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
        projectId: projectID,
        project: projectQuery().data,
        loading: projectQuery().isPending,
        projects: projects().data,
        organizationId: orgId,
        organization: orgName,
      };
    }
    return {
      organizationId: organizationID,
      loading: Boolean(organizationID) && organizations().isPending,
      organization: organizations().data?.find(
        (item) => item.id === organizationID,
      )?.name,
    };
  });
  return <Console {...state()}>{props.children}</Console>;
}
