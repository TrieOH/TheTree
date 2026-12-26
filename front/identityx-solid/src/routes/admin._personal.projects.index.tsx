import { createFileRoute } from "@tanstack/solid-router";
import { ProjectsPage } from "@/features/projects/ui/ProjectsPage";

export const Route = createFileRoute("/admin/_personal/projects/")({
  component: ProjectsPage,
});
