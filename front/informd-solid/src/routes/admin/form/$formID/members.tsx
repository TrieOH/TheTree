import { createFileRoute } from "@tanstack/solid-router";
import { useMutation, useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { FormMemberRole } from "@trieoh/informd-api/schemas";
import { Button, PaginatedContainer, toast } from "@trieoh/ui-solid";
import { For, Show, createMemo, createSignal } from "solid-js";
import Plus from "~icons/lucide/plus";
import {
  allUserArchivedFormsQueryOptions,
  allUserFormsQueryOptions,
  formResponseCountQueryOptions,
} from "@/features/forms/api";
import {
  addMemberToFormFn,
  allFormsMembersQueryOptions,
  removeMemberFromFormFn,
} from "@/features/forms/api/member";
import type { FormI } from "@/features/forms/model";
import type { FormMemberI, MemberAddToFormI } from "@/features/forms/model/member";
import { memberAddToFormSchema } from "@/features/forms/model/member";
import FormAdminHeader from "@/features/forms/ui/form-admin-header";
import { MemberCard } from "@/features/forms/ui/member-card";
import {
  allNamespacesArchivedFormsQueryOptions,
  allNamespacesFormsQueryOptions,
} from "@/features/namespaces/api";
import { useLayoutHeader } from "@/shared/lib/hooks/layout-context";
import { appQueryClient, errorMessage } from "@/shared/lib/query-client";
import { warmQueries } from "@/shared/lib/route-data";
import FormModal from "@/widgets/modal/form-modal";
import { ConfirmModal } from "@/widgets/modal/modal";

// The form itself comes from the (personal or namespace) form lists.
const formsQueryOptions = (namespaceID?: string) =>
  namespaceID ? allNamespacesFormsQueryOptions(namespaceID) : allUserFormsQueryOptions();
const archivedFormsQueryOptions = (namespaceID?: string) =>
  namespaceID
    ? allNamespacesArchivedFormsQueryOptions(namespaceID)
    : allUserArchivedFormsQueryOptions();

export const Route = createFileRoute("/admin/form/$formID/members")({
  loaderDeps: ({ search }) => ({ namespaceID: search.namespaceID }),
  loader: ({ params, deps }) =>
    warmQueries(appQueryClient, [
      allFormsMembersQueryOptions(params.formID),
      formsQueryOptions(deps.namespaceID),
      archivedFormsQueryOptions(deps.namespaceID),
      formResponseCountQueryOptions(params.formID),
    ]),
  component: RouteComponent,
});

const ROLE_OPTIONS = [
  { value: FormMemberRole.member, label: "Member" },
  { value: FormMemberRole.admin, label: "Admin" },
  { value: FormMemberRole.owner, label: "Owner" },
];

function RouteComponent() {
  const queryClient = useQueryClient();
  const { auth } = useAuth();
  const params = Route.useParams();
  const search = Route.useSearch();
  const formID = () => params().formID;
  const namespaceID = () => search().namespaceID;

  const membersQuery = useQuery(() => allFormsMembersQueryOptions(formID()));
  const members = () => membersQuery().data ?? [];
  const membersKey = () => allFormsMembersQueryOptions(formID()).queryKey;

  const formsQuery = useQuery(() => formsQueryOptions(namespaceID()));
  const archivedFormsQuery = useQuery(() => archivedFormsQueryOptions(namespaceID()));
  const form = createMemo(() =>
    [...(formsQuery().data ?? []), ...(archivedFormsQuery().data ?? [])].find(
      (f) => f.id === formID(),
    ),
  );

  const countQuery = useQuery(() => formResponseCountQueryOptions(formID()));
  const responseCount = () => countQuery().data?.count ?? 0;

  const updateFormData = (updatedForm: FormI) => {
    const replace = (old: FormI[] = []) =>
      old.map((f) => (f.id === formID() ? updatedForm : f));
    queryClient.setQueryData<FormI[]>(formsQueryOptions(namespaceID()).queryKey, replace);
    queryClient.setQueryData<FormI[]>(archivedFormsQueryOptions(namespaceID()).queryKey, replace);
  };

  const [filter, setFilter] = createSignal("");
  const [isCreateOpen, setIsCreateOpen] = createSignal(false);
  const [memberToRemove, setMemberToRemove] = createSignal<FormMemberI | null>(null);

  const count = () => members().length;

  useLayoutHeader(() => (
    <Show when={form()}>
      {(current) => (
        <FormAdminHeader
          title="Members"
          description={
            count() === 0
              ? "No members yet in this form"
              : `${count()} member${count() !== 1 ? "s" : ""} in this form`
          }
          form={current()}
          namespaceID={namespaceID()}
          responseCount={responseCount()}
          onUpdate={updateFormData}
        />
      )}
    </Show>
  ));

  const addMember = useMutation<unknown, unknown, MemberAddToFormI>({
    mutationFn: (data) => addMemberToFormFn(data, formID()),
    onSuccess: (_, variables) => {
      const userId = auth.profile()?.id;
      if (userId) {
        queryClient.setQueryData<FormMemberI[]>(membersKey(), (old = []) => [
          ...old,
          {
            user_id: variables.user_id,
            role: variables.role,
            added_by: userId,
            added_at: new Date().toISOString(),
            form_id: formID(),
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
    mutationFn: (userId) => removeMemberFromFormFn(userId, formID()),
    onSuccess: (_, userId) => {
      queryClient.setQueryData<FormMemberI[]>(membersKey(), (old = []) =>
        old.filter((member) => member.user_id !== userId),
      );
      toast.success("Member removed successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to remove member")),
  });

  return (
    <div>
      <PaginatedContainer<FormMemberI>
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
      <FormModal<MemberAddToFormI>
        title="Add Member"
        description="Invite a user to join this form."
        buttonTitle="Add Member"
        schema={memberAddToFormSchema}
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
        description="Are you sure you want to remove this member from the form? This action cannot be undone."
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
