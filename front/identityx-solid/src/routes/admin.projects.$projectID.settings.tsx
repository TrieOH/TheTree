import { createFileRoute } from "@tanstack/solid-router";
import {
  createSchema,
  Schema,
  uuid,
} from "@trieoh/front-core-solid/effect-schema";
import {
  ProjectSettingsPage,
  settingsTabs,
} from "@/features/projects/ui/ProjectSettingsPage";

const searchSchema = createSchema(
  Schema.Struct({
    tab: Schema.optional(Schema.Literals(settingsTabs)),
    /** Who to ban, picked in the actors list. */
    user: Schema.optional(Schema.String.pipe(uuid())),
  }),
);

export const Route = createFileRoute("/admin/projects/$projectID/settings")({
  validateSearch: (search: Record<string, unknown>) => {
    const parsed = searchSchema.safeParse(search);
    return parsed.success ? parsed.data : {};
  },
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  const search = Route.useSearch();
  return (
    <ProjectSettingsPage
      projectId={params().projectID}
      initialTab={search().tab}
      banUser={search().user}
    />
  );
}
