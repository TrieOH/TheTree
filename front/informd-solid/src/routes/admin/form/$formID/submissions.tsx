import { createFileRoute } from "@tanstack/solid-router";
import { useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { PaginatedContainer } from "@trieoh/ui-solid";
import { createMemo, createSignal, For, Match, Show, Switch } from "solid-js";
import FileText from "~icons/lucide/file-text";
import { allUserArchivedFormsQueryOptions, allUserFormsQueryOptions } from "@/features/forms/api";
import type { FormI } from "@/features/forms/model";
import FormAdminHeader from "@/features/forms/ui/form-admin-header";
import {
  allNamespacesArchivedFormsQueryOptions,
  allNamespacesFormsQueryOptions,
} from "@/features/namespaces/api";
import { allFormsResponsesQueryOptions } from "@/features/submissions/api";
import { deriveSubmissions } from "@/features/submissions/model";
import type { SubmissionSummaryI } from "@/features/submissions/model";
import FormHeader from "@/features/submissions/ui/form-header";
import ResponseCard from "@/features/submissions/ui/response-card";
import { SubmissionDetail } from "@/features/submissions/ui/submission-details";
import { useLayoutHeader } from "@/shared/lib/hooks/layout-context";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/form/$formID/submissions")({
  loader: ({ params }) =>
    warmQuery(appQueryClient, allFormsResponsesQueryOptions(params.formID)),
  component: SubmissionsComponent,
});

function SubmissionsComponent() {
  const params = Route.useParams();
  const search = Route.useSearch();
  const queryClient = useQueryClient();

  const [selectedResponder, setSelectedResponder] = createSignal<string | null>(null);
  const [filterText, setFilterText] = createSignal("");

  const fullFormQuery = useQuery(() => allFormsResponsesQueryOptions(params().formID));
  const fullForm = () => fullFormQuery().data ?? null;

  const submissions = createMemo(
    () => {
      const data = fullForm();
      return data ? deriveSubmissions(data) : [];
    },
    { name: "submissions.list" },
  );

  const formsOptions = () => {
    const namespaceID = search().namespaceID;
    return namespaceID
      ? allNamespacesFormsQueryOptions(namespaceID)
      : allUserFormsQueryOptions();
  };
  const archivedFormsOptions = () => {
    const namespaceID = search().namespaceID;
    return namespaceID
      ? allNamespacesArchivedFormsQueryOptions(namespaceID)
      : allUserArchivedFormsQueryOptions();
  };

  const formsQuery = useQuery<FormI[]>(() => formsOptions());
  const archivedFormsQuery = useQuery<FormI[]>(() => archivedFormsOptions());

  const form = createMemo(
    () =>
      [...(formsQuery().data ?? []), ...(archivedFormsQuery().data ?? [])].find(
        (f) => f.id === params().formID,
      ),
    { name: "submissions.form" },
  );

  const updateFormData = (updatedForm: FormI) => {
    const formID = params().formID;
    const replace = (oldData: FormI[] = []) =>
      oldData.map((f) => (f.id === formID ? updatedForm : f));
    queryClient.setQueryData(formsOptions().queryKey, replace);
    queryClient.setQueryData(archivedFormsOptions().queryKey, replace);
  };

  const responseCount = () => submissions().length;

  useLayoutHeader(() => (
    <Show when={form()}>
      {(f) => (
        <FormAdminHeader
          title="Submissions"
          description={
            responseCount() === 0
              ? `No submissions yet for ${f().title}`
              : `${responseCount()} submission${responseCount() !== 1 ? "s" : ""} for ${f().title}`
          }
          form={f()}
          namespaceID={search().namespaceID}
          responseCount={responseCount()}
          onUpdate={updateFormData}
        />
      )}
    </Show>
  ));

  return (
    <Switch>
      <Match when={fullFormQuery().isLoading || formsQuery().isLoading}>
        <div class="flex flex-col items-center justify-center min-h-100 gap-4">
          <div class="size-10 rounded-full border-4 border-primary/20 border-t-primary animate-spin" />
          <p class="text-sm font-medium text-muted-foreground animate-pulse">
            Loading submissions...
          </p>
        </div>
      </Match>

      <Match when={!fullForm() || !form()}>
        <div class="flex flex-col items-center justify-center min-h-100 gap-4 p-8 text-center">
          <div class="size-16 rounded-2xl bg-muted flex items-center justify-center">
            <FileText class="size-8 text-muted-foreground" />
          </div>
          <div class="space-y-1">
            <h2 class="text-lg font-bold text-foreground">Form not found</h2>
            <p class="text-sm text-muted-foreground max-w-62.5">
              We couldn't find the form you're looking for or it might have been deleted.
            </p>
          </div>
        </div>
      </Match>

      <Match when={fullForm()}>
        {(data) => (
          <div class="space-y-2">
            <FormHeader form={data().form} />
            <PaginatedContainer<SubmissionSummaryI>
              items={submissions()}
              layout="list"
              pageSize={10}
              locale="en"
              sortFields={[
                { key: "responder", label: "Respondent" },
                { key: "completed_at", label: "Date" },
              ]}
              filterValue={filterText()}
              onFilterChange={setFilterText}
              filterFields={["responder"]}
              filterPlaceholder="Search by respondent email…"
              itemLabel="responses"
              renderItems={(slice) => (
                <For each={slice}>
                  {(item) => (
                    <ResponseCard
                      data={item}
                      steps={data().steps}
                      isSelected={selectedResponder() === item.responder}
                      onClick={() => setSelectedResponder(item.responder)}
                    />
                  )}
                </For>
              )}
            />
            <SubmissionDetail
              fullForm={data()}
              responder={selectedResponder()}
              onClose={() => setSelectedResponder(null)}
            />
          </div>
        )}
      </Match>
    </Switch>
  );
}
