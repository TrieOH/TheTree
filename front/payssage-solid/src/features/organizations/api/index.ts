import type { OrganizationMember } from "@trieoh/payssage-api/schemas";
import {
  useCreateInvitationForm,
  useCreateOrganizationForm,
  useSetOrganizationMemberRoleForm,
} from "@gen/forms";
import {
  acceptInvitationMutation,
  change,
  declineInvitationMutation,
  getOrganizationMemberByEmailQuery,
  leaveOrganizationMutation,
  listInvitationsQuery,
  listMyInvitationsQuery,
  listOrganizationMembersQuery,
  removeOrganizationMemberMutation,
  revokeInvitationMutation,
} from "@gen/queries";
import { useMutation, useQueryClient } from "@trieoh/front-core-solid";
import { organizationsQuery } from "@/features/admin/api/workspace";
import { put, without } from "@/shared/lib/cached-list";
import { formErrors } from "@/shared/lib/forms";
import { auditLog, send } from "@/shared/lib/queries";
import { LIVE } from "@/shared/lib/query-client";
import { useRefresh } from "@/shared/lib/use-refresh";
import {
  invitationRole,
  slugHelp,
  type InvitationRole,
} from "../model/organization";

export const membersQuery = (org: string) => ({
  ...listOrganizationMembersQuery(org),
  staleTime: LIVE,
});
/** The ones the person got. */
export const invitationsQuery = (verified: boolean) => ({
  ...listMyInvitationsQuery(),
  enabled: verified,
  staleTime: LIVE,
});
/** The invitations an organization sent, that nobody answered yet. */
export const openInvitationsQuery = (org: string) => ({
  ...listInvitationsQuery(org),
  staleTime: LIVE,
});
/** Only the list itself: the deleted ones are another call of the same query. */
const organizationList = { ...organizationsQuery, exact: true };

export const useOrganizationForm = (onCreated: (id: string) => void) =>
  useCreateOrganizationForm(() => ({}), {
    refresh: auditLog,
    update: (_, org) => [change(organizationsQuery, put(org))],
    errors: formErrors(
      "Não foi possível criar a organização. Tente novamente.",
    ),
    rules: { invalid: slugHelp },
    onSuccess: (org) => onCreated(org.id),
  });
export const useInviteForm = (org: string, onInvited: () => void) =>
  useCreateInvitationForm(() => ({ organizationId: org, role: "member" }), {
    refresh: auditLog,
    update: (_, sent) => [change(listInvitationsQuery(org), put(sent))],
    errors: formErrors(
      "Não foi possível convidar. Confira o e-mail e tente de novo.",
    ),
    rules: { invalid: "Confira este e-mail." },
    about: { "invitation-pending": "email" },
    onSuccess: onInvited,
  });
/** Who is in it, and who was invited. */
const teamOf = (org: string) => [
  listOrganizationMembersQuery(org),
  listInvitationsQuery(org),
];
export function useRevokeInvitation(org: string) {
  const refresh = useRefresh();
  const { mutationFn } = revokeInvitationMutation(useQueryClient(), {
    update: ({ invitationId }) => [
      change(listInvitationsQuery(org), without(invitationId)),
    ],
  });
  return useMutation({
    mutationFn: (id: string) =>
      mutationFn({ organizationId: org, invitationId: id }),
    // They may have just accepted it.
    onError: () => void refresh(...teamOf(org)),
  });
}
export function useInvitationResponse() {
  const client = useQueryClient();
  const refresh = useRefresh();
  const answered = {
    update: ({ invitationId }: { invitationId: string }) => [
      change(listMyInvitationsQuery(), without(invitationId)),
    ],
  };
  const accepting = acceptInvitationMutation(client, answered);
  const declining = declineInvitationMutation(client, answered);
  return useMutation({
    mutationFn: async ({ id, accept }: { id: string; accept: boolean }) => {
      const { mutationFn } = accept ? accepting : declining;
      await mutationFn({ invitationId: id });
    },
    onSuccess: async (_, { accept }) => {
      if (accept) await refresh(organizationList);
    },
    // It may have been cancelled.
    onError: () => void refresh(listMyInvitationsQuery),
  });
}
export function useRoleForm(
  member: OrganizationMember,
  role: InvitationRole,
  onChanged: (role: InvitationRole) => void,
) {
  const org = member.organization_id;
  return useSetOrganizationMemberRoleForm(
    () => ({ organizationId: org, memberId: member.member_id, role }),
    {
      refresh: auditLog,
      update: (_, changed) => [
        change(listOrganizationMembersQuery(org), (members) =>
          members.map((old) =>
            old.member_id === changed.member_id ? changed : old,
          ),
        ),
      ],
      errors: formErrors("Não foi possível mudar. Tente de novo.", {
        "not-org-member": "Essa pessoa já saiu da equipe.",
      }),
      onSuccess: (changed) => onChanged(invitationRole(changed.role)),
    },
  );
}
export function useRemoveMember(org: string) {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (email: string) =>
      send(removeOrganizationMemberMutation, {
        organizationId: org,
        data: { actor_email: email },
      }),
    // The invitations they sent go with them.
    onSuccess: () => refresh(...teamOf(org)),
  });
}
export function useLeaveOrganization(organizationId: string) {
  // The page of it closes before the list comes, or it would say it is gone.
  const refresh = useRefresh();
  return useMutation({
    mutationFn: () => send(leaveOrganizationMutation, { organizationId }),
    onSuccess: () => void refresh(organizationList),
  });
}

/** The person of the team who uses an e-mail. The list only has their IDs. */
export const useFindMember = (org: string) =>
  useMutation({
    mutationFn: (email: string) =>
      getOrganizationMemberByEmailQuery(org, email).queryFn(),
  });
