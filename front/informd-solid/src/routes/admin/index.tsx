import { createFileRoute } from "@tanstack/solid-router";
import { useMutation, useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button, PaginatedContainer, toast } from "@trieoh/ui-solid";
import { For, createMemo, createSignal } from "solid-js";
import Plus from "~icons/lucide/plus";
import { allNamespacesQueryOptions, createNamespaceFn } from "@/features/namespaces/api";
import type { NamespaceCreateI, NamespaceI } from "@/features/namespaces/model";
import { namespaceCreateSchema } from "@/features/namespaces/model";
import {
  NamespaceCard,
  type NamespaceWithOwnershipI,
} from "@/features/namespaces/ui/namespace-card";
import { appQueryClient, errorMessage } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";
import type { FieldDefinition } from "@/shared/model/form-types";
import FormModal from "@/widgets/modal/form-modal";

export const Route = createFileRoute("/admin/")({
  loader: () => warmQuery(appQueryClient, allNamespacesQueryOptions()),
  component: RouteComponent,
});

const NAMESPACE_FIELDS: FieldDefinition<NamespaceCreateI>[] = [
  {
    name: "name",
    label: "Namespace Name",
    placeholder: "Enter namespace name...",
    type: "text",
  },
];

function RouteComponent() {
  const { auth } = useAuth();
  const userId = () => auth.profile()?.id ?? null;
  const [filter, setFilter] = createSignal("");
  const [isCreateOpen, setIsCreateOpen] = createSignal(false);
  const queryClient = useQueryClient();
  const namespacesQuery = useQuery(allNamespacesQueryOptions());

  const namespaces = createMemo<NamespaceWithOwnershipI[]>(() => {
    const unique = [
      ...new Map((namespacesQuery().data ?? []).map((ns) => [ns.id, ns])).values(),
    ];
    return unique.map((namespace) => ({
      ...namespace,
      ownership: namespace.owner_id === userId() ? "owner" : "member",
    }));
  });

  const createNamespace = useMutation<NamespaceI, unknown, NamespaceCreateI>({
    mutationFn: (data) => createNamespaceFn(data),
    onSuccess: (namespace) => {
      queryClient.setQueryData<NamespaceI[]>(allNamespacesQueryOptions().queryKey, (old = []) => [
        namespace,
        ...old,
      ]);
      setIsCreateOpen(false);
      toast.success("Namespace created successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to create namespace")),
  });

  return (
    <div class="flex flex-wrap p-4">
      <PaginatedContainer<NamespaceWithOwnershipI>
        locale="en"
        items={namespaces()}
        layout="grid"
        minItemWidth="18rem"
        pageSize={10}
        sortFields={[
          { key: "name", label: "Name" },
          { key: "ownership", label: "Ownership" },
        ]}
        gap="6"
        filterValue={filter()}
        onFilterChange={setFilter}
        filterFields={["name", "ownership"]}
        filterPlaceholder="Filter by name, owner, member..."
        itemLabel="namespaces"
        class="w-full"
        headerActions={
          <Button
            onClick={() => setIsCreateOpen(true)}
            size="icon"
            variant="outline"
            aria-label="Create Namespace"
            class="sm:w-auto px-3 rounded-sm"
          >
            <Plus class="size-4" />
            <span class="hidden sm:inline ml-2">Create Namespace</span>
          </Button>
        }
        renderItems={(slice) => (
          <For each={slice}>{(item) => <NamespaceCard data={item} />}</For>
        )}
      />

      <FormModal<NamespaceCreateI>
        isOpen={isCreateOpen()}
        onClose={() => setIsCreateOpen(false)}
        title="Create Namespace"
        description="Namespaces allow you to group your resources and manage permissions."
        formId="create-namespace-form"
        buttonTitle="Create Namespace"
        fields={NAMESPACE_FIELDS}
        schema={namespaceCreateSchema}
        onSubmit={(data) => void createNamespace.mutateAsync(data).catch(() => undefined)}
        disabled={createNamespace.result().isPending}
      />
    </div>
  );
}
