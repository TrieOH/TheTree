import { createFileRoute } from "@tanstack/solid-router";
import { Schema, createSchema } from "@trieoh/front-core-solid";
import { allFormsAnswerableQueryOptions } from "@/features/submissions/api";
import FormContainer from "@/features/submissions/ui/form-view/form-container";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

// The React route had no search schema; `namespace_id` is accepted (and
// ignored) so the "View Form" link in the form admin header typechecks.
const viewSearchSchema = createSchema(
  Schema.Struct({
    namespace_id: Schema.optional(Schema.String),
  }),
);

// Public: no guard. The answerable form and the submission use the public
// transport, so anonymous respondents can fill the form.
export const Route = createFileRoute("/view/$formID")({
  validateSearch: viewSearchSchema,
  loader: ({ params }) =>
    warmQuery(appQueryClient, allFormsAnswerableQueryOptions(params.formID)),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();

  return (
    <main class="flex min-h-screen items-center justify-center bg-background p-4">
      <FormContainer formId={params().formID} />
    </main>
  );
}
