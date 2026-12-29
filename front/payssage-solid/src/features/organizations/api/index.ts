import type { OrganizationMember } from "@trieoh/payssage-api/schemas";
import {
  useCreateInvitationForm,
  useCreateOrganizationForm,
  useSetOrganizationMemberRoleForm,
} from "@gen/forms";
import {
  acceptInvitationMutation,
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
import { useCache } from "@/shared/lib/use-cache";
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

export function useOrganizationForm(onCreated: (id: string) => void) {
  const { edit } = useCache();
  return useCreateOrganizationForm(() => ({}), {
    refresh: auditLog,
    errors: formErrors(
      "Não foi possível criar a organização. Tente novamente.",
    ),
    rules: { invalid: slugHelp },
    onSuccess: async (org) => {
      await edit(organizationsQuery, put(org));
      onCreated(org.id);
    },
  });
}
export function useInviteForm(org: string, onInvited: () => void) {
  const { edit } = useCache();
  return useCreateInvitationForm(
    () => ({ organizationId: org, role: "member" }),
    {
      refresh: auditLog,
      errors: formErrors(
        "Não foi possível convidar. Confira o e-mail e tente de novo.",
      ),
      rules: { invalid: "Confira este e-mail." },
      about: { "invitation-pending": "email" },
      onSuccess: async (invitation) => {
        await edit(listInvitationsQuery(org), put(invitation));
        onInvited();
      },
    },
  );
}
/** Who is in it, and who was invited. */
const teamOf = (org: string) => [
  listOrganizationMembersQuery(org),
  listInvitationsQuery(org),
];
export function useRevokeInvitation(org: string) {
  const { edit, refresh } = useCache();
  return useMutation({
    mutationFn: (id: string) =>
      send(revokeInvitationMutation, { organizationId: org, invitationId: id }),
    onSuccess: (_, id) => edit(listInvitationsQuery(org), without(id)),
    // They may have just accepted it.
    onError: () => void refresh(...teamOf(org)),
  });
}
export function useInvitationResponse() {
  const { edit, refresh } = useCache();
  return useMutation({
    mutationFn: ({ id, accept }: { id: string; accept: boolean }) =>
      send(accept ? acceptInvitationMutation : declineInvitationMutation, {
        invitationId: id,
      }),
    onSuccess: async (_, { id, accept }) => {
      await edit(listMyInvitationsQuery(), without(id));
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
  const { edit } = useCache();
  const org = member.organization_id;
  return useSetOrganizationMemberRoleForm(
    () => ({ organizationId: org, memberId: member.member_id, role }),
    {
      refresh: auditLog,
      errors: formErrors("Não foi possível mudar. Tente de novo.", {
        "not-org-member": "Essa pessoa já saiu da equipe.",
      }),
      onSuccess: async (changed) => {
        await edit(listOrganizationMembersQuery(org), (members) =>
          members.map((old) =>
            old.member_id === changed.member_id ? changed : old,
          ),
        );
        onChanged(invitationRole(changed.role));
      },
    },
  );
}
export function useRemoveMember(org: string) {
  const { refresh } = useCache();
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
  const { mutationFn } = leaveOrganizationMutation(useQueryClient(), {
    refresh: [organizationList],
  });
  return useMutation({ mutationFn: () => mutationFn({ organizationId }) });
}

/** The person of the team who uses an e-mail. The list only has their IDs. */
export const useFindMember = (org: string) =>
  useMutation({
    mutationFn: (email: string) =>
      getOrganizationMemberByEmailQuery(org, email).queryFn(),
  });
