import { createFileRoute } from "@tanstack/solid-router";
import { projectsQueryOptions } from "@/features/projects/api";
import { ProjectsPage } from "@/features/projects/ui/ProjectsPage";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/projects/")({
  loader: () => warmQuery(appQueryClient, projectsQueryOptions()),
  component: ProjectsPage,
});
