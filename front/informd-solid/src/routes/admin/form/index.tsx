import { createFileRoute } from "@tanstack/solid-router";
import { Schema, createSchema, useMutation, useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { toast } from "@trieoh/ui-solid";
import {
  allUserArchivedFormsQueryOptions,
  allUserFormsQueryOptions,
  createFormFn,
} from "@/features/forms/api";
import type { FormCreateI, FormI } from "@/features/forms/model";
import { FormsView } from "@/features/forms/ui/forms-view";
import {
  allNamespacesArchivedFormsQueryOptions,
  allNamespacesFormsQueryOptions,
  createFormOnNamespaceFn,
} from "@/features/namespaces/api";
import { appQueryClient, errorMessage } from "@/shared/lib/query-client";
import { warmQueries } from "@/shared/lib/route-data";

const formsSearchSchema = createSchema(
  Schema.Struct({
    namespaceID: Schema.optional(Schema.String),
  }),
);

// Personal forms, or a namespace's forms when `?namespaceID=` is set.
const formsQueryOptions = (namespaceID?: string) =>
  namespaceID ? allNamespacesFormsQueryOptions(namespaceID) : allUserFormsQueryOptions();
const archivedFormsQueryOptions = (namespaceID?: string) =>
  namespaceID
    ? allNamespacesArchivedFormsQueryOptions(namespaceID)
    : allUserArchivedFormsQueryOptions();

export const Route = createFileRoute("/admin/form/")({
  validateSearch: formsSearchSchema,
  loaderDeps: ({ search }) => ({ namespaceID: search.namespaceID }),
  loader: ({ deps }) =>
    warmQueries(appQueryClient, [
      formsQueryOptions(deps.namespaceID),
      archivedFormsQueryOptions(deps.namespaceID),
    ]),
  component: RouteComponent,
});

function RouteComponent() {
  const search = Route.useSearch();
  const namespaceID = () => search().namespaceID;
  const queryClient = useQueryClient();

  const formsQuery = useQuery(() => formsQueryOptions(namespaceID()));
  const archivedFormsQuery = useQuery(() => archivedFormsQueryOptions(namespaceID()));
  const allForms = () => [...(formsQuery().data ?? []), ...(archivedFormsQuery().data ?? [])];

  const createForm = useMutation<FormI, unknown, FormCreateI>({
    mutationFn: (data) => {
      const id = namespaceID();
      return id ? createFormOnNamespaceFn(id, data) : createFormFn(data);
    },
    onSuccess: (form) => {
      queryClient.setQueryData<FormI[]>(formsQueryOptions(namespaceID()).queryKey, (old = []) => [
        form,
        ...old,
      ]);
      toast.success("Form created successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to create form")),
  });

  return (
    <div class="p-6">
      <FormsView
        forms={allForms()}
        onCreate={(data) => void createForm.mutateAsync(data).catch(() => undefined)}
        isCreating={createForm.result().isPending}
        title={namespaceID() ? "Namespace Forms" : "My Forms"}
        description={namespaceID() ? "in this namespace" : "associated with your account"}
      />
    </div>
  );
}
