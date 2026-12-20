import { createFileRoute } from "@tanstack/solid-router";
import { useMutation, useQueryClient } from "@trieoh/front-core-solid";
import { Button, PaginatedContainer, toast } from "@trieoh/ui-solid";
import { For, createSignal } from "solid-js";
import Plus from "~icons/lucide/plus";
import { allApiKeysQueryOptions, createApiKeyFn, revokeApiKeyFn } from "@/features/keys/api";
import type { ApiKeyCreateI, ApiKeyCreateResponseI, ApiKeyI } from "@/features/keys/model";
import { apiKeyCreateSchema } from "@/features/keys/model";
import { ApiKeyCreatedModal } from "@/features/keys/ui/api-key-created-modal";
import { APIKeyCard } from "@/features/keys/ui/key-card";
import { errorMessage } from "@/shared/lib/query-client";
import type { FieldDefinition } from "@/shared/model/form-types";
import FormModal from "@/widgets/modal/form-modal";
import { ConfirmModal } from "@/widgets/modal/modal";

export const Route = createFileRoute("/admin/keys")({
  component: RouteComponent,
});

const KEYS_FIELDS: FieldDefinition<ApiKeyCreateI>[] = [
  {
    name: "name",
    label: "API Key Name",
    placeholder: "Enter API key name...",
    type: "text",
  },
];

// TODO: the Informd API has no API key endpoints yet; like the React app, the
// list shows mock keys (the page is not linked from the sidebar).
const MOCK_API_KEYS: ApiKeyI[] = [
  {
    id: "1",
    name: "My First API Key",
    prefix: "abc123",
    revoked_at: undefined,
    created_at: new Date().toISOString(),
  },
  {
    id: "2",
    name: "Old API Key",
    prefix: "def456",
    revoked_at: new Date(Date.now() - 1000 * 60 * 60 * 24).toISOString(), // revoked 1 day ago
    created_at: new Date(Date.now() - 1000 * 60 * 60 * 24 * 30).toISOString(), // created 30 days ago
  },
];

function RouteComponent() {
  const queryClient = useQueryClient();
  const [filter, setFilter] = createSignal("");
  const [isCreateOpen, setIsCreateOpen] = createSignal(false);
  const [keyToRemove, setKeyToRemove] = createSignal<ApiKeyI | null>(null);
  const [newlyCreatedKey, setNewlyCreatedKey] = createSignal<ApiKeyCreateResponseI | null>(null);

  const createApiKey = useMutation<ApiKeyCreateResponseI, unknown, ApiKeyCreateI>({
    mutationFn: (data) => createApiKeyFn(data),
    onSuccess: (apiKey) => {
      queryClient.setQueryData<ApiKeyI[]>(allApiKeysQueryOptions().queryKey, (old = []) => [
        apiKey,
        ...old,
      ]);
      setIsCreateOpen(false);
      setNewlyCreatedKey(apiKey);
      toast.success("API key created successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to create API key")),
  });

  const revokeApiKey = useMutation<unknown, unknown, string>({
    mutationFn: (id) => revokeApiKeyFn(id),
    onSuccess: (_, id) => {
      queryClient.setQueryData<ApiKeyI[]>(allApiKeysQueryOptions().queryKey, (old = []) =>
        old.filter((key) => key.id !== id),
      );
      setKeyToRemove(null);
      toast.success("API key revoked successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to revoke API key")),
  });

  return (
    <div class="flex flex-wrap p-4">
      <PaginatedContainer<ApiKeyI>
        locale="en"
        items={MOCK_API_KEYS}
        layout="list"
        pageSize={10}
        sortFields={[{ key: "name", label: "Name" }]}
        filterValue={filter()}
        onFilterChange={setFilter}
        filterFields={["name"]}
        filterPlaceholder="Filter by name…"
        itemLabel="api keys"
        class="w-full"
        headerActions={
          <Button
            onClick={() => setIsCreateOpen(true)}
            size="icon"
            variant="outline"
            aria-label="Add API Key"
            class="sm:w-auto px-3 rounded-sm"
          >
            <Plus class="size-4" />
            <span class="hidden sm:inline ml-2">Add API Key</span>
          </Button>
        }
        renderItems={(slice) => (
          <For each={slice}>{(item) => <APIKeyCard data={item} onRevoke={setKeyToRemove} />}</For>
        )}
      />
      <FormModal<ApiKeyCreateI>
        isOpen={isCreateOpen()}
        onClose={() => setIsCreateOpen(false)}
        title="Create API Key"
        description="API keys allow you to authenticate and authorize requests to the API."
        formId="create-api-key-form"
        buttonTitle="Create API Key"
        fields={KEYS_FIELDS}
        schema={apiKeyCreateSchema}
        onSubmit={(data) => void createApiKey.mutateAsync(data).catch(() => undefined)}
        disabled={createApiKey.result().isPending}
      />

      {/* New Key Result Modal */}
      <ApiKeyCreatedModal
        apiKey={newlyCreatedKey()}
        isOpen={newlyCreatedKey() !== null}
        onClose={() => setNewlyCreatedKey(null)}
      />

      {/* Revoke Confirmation Modal */}
      <ConfirmModal
        title="Revoke API Key"
        description="Are you sure you want to revoke this API key? This action will immediately invalidate the key and cannot be undone."
        confirmText="Revoke Key"
        variant="destructive"
        isOpen={keyToRemove() !== null}
        onClose={() => setKeyToRemove(null)}
        onConfirm={() => {
          const key = keyToRemove();
          if (key) {
            void revokeApiKey.mutateAsync(key.id).catch(() => undefined);
            setKeyToRemove(null);
          }
        }}
        isLoading={revokeApiKey.result().isPending}
      />
    </div>
  );
}
