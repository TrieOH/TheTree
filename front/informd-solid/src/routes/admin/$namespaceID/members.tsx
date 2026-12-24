import { createFileRoute } from "@tanstack/solid-router";
import { useMutation, useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { NamespaceMemberRole } from "@trieoh/informd-api/schemas";
import { Button, PaginatedContainer, toast } from "@trieoh/ui-solid";
import { For, createSignal } from "solid-js";
import Plus from "~icons/lucide/plus";
import {
  addMemberToNamespaceFn,
  allNamespacesMembersQueryOptions,
  removeMemberFromNamespaceFn,
} from "@/features/namespaces/api";
import type { MemberAddToNamespaceI, NamespaceMemberI } from "@/features/namespaces/model";
import { memberAddToNamespaceSchema } from "@/features/namespaces/model";
import { MemberCard } from "@/features/namespaces/ui/member-card";
import { useLayoutHeader } from "@/shared/lib/hooks/layout-context";
import { appQueryClient, errorMessage } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";
import FormModal from "@/widgets/modal/form-modal";
import { ConfirmModal } from "@/widgets/modal/modal";

export const Route = createFileRoute("/admin/$namespaceID/members")({
  loader: ({ params }) =>
    warmQuery(appQueryClient, allNamespacesMembersQueryOptions(params.namespaceID)),
  component: RouteComponent,
});

const ROLE_OPTIONS = [
  { value: NamespaceMemberRole.member, label: "Member" },
  { value: NamespaceMemberRole.admin, label: "Admin" },
  { value: NamespaceMemberRole.owner, label: "Owner" },
];

function RouteComponent() {
  const queryClient = useQueryClient();
  const { auth } = useAuth();
  const params = Route.useParams();
  const namespaceID = () => params().namespaceID;
  const membersQuery = useQuery(() => allNamespacesMembersQueryOptions(namespaceID()));
  const members = () => membersQuery().data ?? [];
  const membersKey = () => allNamespacesMembersQueryOptions(namespaceID()).queryKey;

  const [filter, setFilter] = createSignal("");
  const [isCreateOpen, setIsCreateOpen] = createSignal(false);
  const [memberToRemove, setMemberToRemove] = createSignal<NamespaceMemberI | null>(null);

  const count = () => members().length;

  useLayoutHeader(() => (
    <div class="flex items-start justify-between">
      <div>
        <h1 class="text-lg font-semibold tracking-tight">Members</h1>
        <p class="text-sm text-muted-foreground">
          {count() === 0
            ? "No members yet in this namespace"
            : `${count()} member${count() !== 1 ? "s" : ""} in this namespace`}
        </p>
      </div>
    </div>
  ));

  const addMember = useMutation<unknown, unknown, MemberAddToNamespaceI>({
    mutationFn: (data) => addMemberToNamespaceFn(namespaceID(), data),
    onSuccess: (_, variables) => {
      const userId = auth.profile()?.id;
      if (userId) {
        queryClient.setQueryData<NamespaceMemberI[]>(membersKey(), (old = []) => [
          ...old,
          {
            user_id: variables.user_id,
            role: variables.role,
            added_by: userId,
            added_at: new Date().toISOString(),
            namespace_id: namespaceID(),
          },
        ]);
      } else {
        void queryClient.invalidateQueries({ queryKey: membersKey() });
      }
      setIsCreateOpen(false);
      toast.success("Member added successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to add member")),
  });

  const removeMember = useMutation<unknown, unknown, string>({
    mutationFn: (userId) => removeMemberFromNamespaceFn(namespaceID(), userId),
    onSuccess: (_, userId) => {
      queryClient.setQueryData<NamespaceMemberI[]>(membersKey(), (old = []) =>
        old.filter((member) => member.user_id !== userId),
      );
      toast.success("Member removed successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to remove member")),
  });

  return (
    <div>
      <PaginatedContainer<NamespaceMemberI>
        locale="en"
        items={members()}
        layout="list"
        pageSize={10}
        sortFields={[{ key: "role", label: "Role" }]}
        filterValue={filter()}
        onFilterChange={setFilter}
        filterFields={["role", "user_id", "added_by"]}
        filterPlaceholder="Filter by role, user or added by…"
        itemLabel="members"
        headerActions={
          <Button
            onClick={() => setIsCreateOpen(true)}
            size="icon"
            variant="outline"
            aria-label="Add Member"
            class="sm:w-auto px-3 rounded-sm"
          >
            <Plus class="size-4" />
            <span class="hidden sm:inline ml-2">Add Member</span>
          </Button>
        }
        renderItems={(slice) => (
          <For each={slice}>{(item) => <MemberCard data={item} onRemove={setMemberToRemove} />}</For>
        )}
      />
      <FormModal<MemberAddToNamespaceI>
        title="Add Member"
        description="Invite a user to join this namespace."
        buttonTitle="Add Member"
        schema={memberAddToNamespaceSchema}
        formId="add-member-form"
        isOpen={isCreateOpen()}
        onClose={() => setIsCreateOpen(false)}
        onSubmit={(data) => void addMember.mutateAsync(data).catch(() => undefined)}
        fields={[
          {
            name: "user_id",
            label: "User ID",
            type: "text",
            placeholder: "e.g. user123",
          },
          {
            name: "role",
            label: "Role",
            type: "select",
            options: ROLE_OPTIONS,
          },
        ]}
        disabled={addMember.result().isPending}
      />
      <ConfirmModal
        title="Remove Member"
        description="Are you sure you want to remove this member from the namespace? This action cannot be undone."
        confirmText="Remove Member"
        variant="destructive"
        isOpen={memberToRemove() !== null}
        onClose={() => setMemberToRemove(null)}
        onConfirm={() => {
          const member = memberToRemove();
          if (member) {
            void removeMember.mutateAsync(member.user_id).catch(() => undefined);
            setMemberToRemove(null);
          }
        }}
        isLoading={removeMember.result().isPending}
      />
    </div>
  );
}
