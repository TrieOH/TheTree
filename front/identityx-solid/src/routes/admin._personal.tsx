import { createFileRoute } from "@tanstack/solid-router";
import { PersonalWorkspace } from "@/features/admin/directory/PersonalWorkspace";
import { organizationsQueryOptions } from "@/features/organizations/api";
import { projectsQueryOptions } from "@/features/projects/api";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQueries } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/_personal")({
  loader: () =>
    warmQueries(appQueryClient, [
      projectsQueryOptions(),
      organizationsQueryOptions(),
    ]),
  component: PersonalWorkspace,
});
