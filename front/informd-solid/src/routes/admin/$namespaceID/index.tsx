import { createFileRoute } from "@tanstack/solid-router";
import { useMutation, useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { toast } from "@trieoh/ui-solid";
import type { FormCreateI, FormI } from "@/features/forms/model";
import { FormsView } from "@/features/forms/ui/forms-view";
import {
  allNamespacesArchivedFormsQueryOptions,
  allNamespacesFormsQueryOptions,
  createFormOnNamespaceFn,
} from "@/features/namespaces/api";
import { useLayoutHeader } from "@/shared/lib/hooks/layout-context";
import { appQueryClient, errorMessage } from "@/shared/lib/query-client";
import { warmQueries } from "@/shared/lib/route-data";

export const Route = createFileRoute("/admin/$namespaceID/")({
  loader: ({ params }) =>
    warmQueries(appQueryClient, [
      allNamespacesFormsQueryOptions(params.namespaceID),
      allNamespacesArchivedFormsQueryOptions(params.namespaceID),
    ]),
  component: RouteComponent,
});

function RouteComponent() {
  const params = Route.useParams();
  const namespaceID = () => params().namespaceID;
  const queryClient = useQueryClient();
  const formsQuery = useQuery(() => allNamespacesFormsQueryOptions(namespaceID()));
  const archivedFormsQuery = useQuery(() => allNamespacesArchivedFormsQueryOptions(namespaceID()));
  const allForms = () => [...(formsQuery().data ?? []), ...(archivedFormsQuery().data ?? [])];

  const count = () => allForms().length;

  useLayoutHeader(() => (
    <div class="flex items-start justify-between">
      <div>
        <h1 class="text-lg font-semibold tracking-tight">Forms</h1>
        <p class="text-sm text-muted-foreground">
          {count() === 0
            ? "No forms yet in this namespace"
            : `${count()} form${count() !== 1 ? "s" : ""} in this namespace`}
        </p>
      </div>
    </div>
  ));

  const createForm = useMutation<FormI, unknown, FormCreateI>({
    mutationFn: (data) => createFormOnNamespaceFn(namespaceID(), data),
    onSuccess: (form) => {
      queryClient.setQueryData<FormI[]>(
        allNamespacesFormsQueryOptions(namespaceID()).queryKey,
        (old = []) => [form, ...old],
      );
      toast.success("Form created successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to create form")),
  });

  return (
    <FormsView
      forms={allForms()}
      onCreate={(data) => void createForm.mutateAsync(data).catch(() => undefined)}
      isCreating={createForm.result().isPending}
      title="" // Title is handled by layout header
      description="" // Description is handled by layout header
    />
  );
}
