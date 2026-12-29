import {
  acceptInvitation,
  createInvitation,
  createOrganization,
  declineInvitation,
  getOrganizationMemberByEmail,
  leaveOrganization,
  listInvitations,
  listMyInvitations,
  listOrganizationMembers,
  removeOrganizationMember,
  revokeInvitation,
  setOrganizationMemberRole,
} from "@trieoh/payssage-api";
import type {
  CreateInvitationRequest,
  CreateOrganizationRequest,
  Invitation,
  OrganizationMember,
  SetOrganizationMemberRoleBody,
} from "@trieoh/payssage-api/schemas";
import { useMutation } from "@trieoh/front-core-solid";
import { dataOf, done, itemsOf, type Signal } from "@/shared/lib/api-response";
import { put, without } from "@/shared/lib/cached-list";
import { LIVE } from "@/shared/lib/query-client";
import { organizationKeys } from "@/shared/lib/query-keys";
import { useCache } from "@/shared/lib/use-cache";

export const membersQuery = (actorId: string | undefined, org: string) => ({
  queryKey: organizationKeys.members(actorId, org),
  staleTime: LIVE,
  queryFn: ({ signal }: Signal) =>
    itemsOf(listOrganizationMembers(org, { signal })),
});
export const invitationsQuery = (
  actorId: string | undefined,
  verified: boolean,
) => ({
  queryKey: organizationKeys.invitations(actorId),
  enabled: verified,
  staleTime: LIVE,
  queryFn: ({ signal }: Signal) => itemsOf(listMyInvitations({ signal })),
});
/** The invitations an organization sent, that nobody answered yet. */
export const openInvitationsQuery = (
  actorId: string | undefined,
  org: string,
) => ({
  queryKey: organizationKeys.openInvitations(actorId, org),
  staleTime: LIVE,
  queryFn: ({ signal }: Signal) => itemsOf(listInvitations(org, { signal })),
});

export function useCreateOrganization() {
  const { actorId, edit } = useCache();
  return useMutation({
    mutationFn: (input: CreateOrganizationRequest) =>
      dataOf(createOrganization(input)),
    onSuccess: (org) => edit(organizationKeys.list(actorId()), put(org)),
  });
}
export function useInvite(org: string) {
  const { actorId, edit } = useCache();
  return useMutation({
    mutationFn: (input: CreateInvitationRequest) =>
      dataOf(createInvitation(org, input)),
    onSuccess: (invitation) =>
      edit(organizationKeys.openInvitations(actorId(), org), put(invitation)),
  });
}
/** Who is in it, and who was invited. */
const teamOf = (actorId: string | undefined, org: string) => [
  organizationKeys.members(actorId, org),
  organizationKeys.openInvitations(actorId, org),
];
export function useRevokeInvitation(org: string) {
  const { actorId, edit, refresh } = useCache();
  return useMutation({
    mutationFn: (id: string) => done(revokeInvitation(org, id)),
    onSuccess: (_, id) =>
      edit(
        organizationKeys.openInvitations(actorId(), org),
        without<Invitation>(id),
      ),
    // They may have just accepted it.
    onError: () => void refresh(...teamOf(actorId(), org)),
  });
}
export function useInvitationResponse() {
  const { actorId, edit, refresh } = useCache();
  return useMutation({
    mutationFn: ({ id, accept }: { id: string; accept: boolean }) =>
      done((accept ? acceptInvitation : declineInvitation)(id)),
    onSuccess: async (_, { id, accept }) => {
      await edit(
        organizationKeys.invitations(actorId()),
        without<Invitation>(id),
      );
      if (accept) await refresh(organizationKeys.list(actorId()));
    },
    // It may have been cancelled.
    onError: () => void refresh(organizationKeys.invitations(actorId())),
  });
}
export function useSetRole(org: string) {
  const { actorId, edit } = useCache();
  return useMutation({
    mutationFn: ({
      id,
      role,
    }: { id: string } & SetOrganizationMemberRoleBody) =>
      dataOf(setOrganizationMemberRole(org, id, { role })),
    onSuccess: (changed) =>
      edit<OrganizationMember>(
        organizationKeys.members(actorId(), org),
        (members) =>
          members.map((member) =>
            member.member_id === changed.member_id ? changed : member,
          ),
      ),
  });
}
export function useRemoveMember(org: string) {
  const { actorId, refresh } = useCache();
  return useMutation({
    mutationFn: (email: string) =>
      done(removeOrganizationMember(org, { actor_email: email })),
    // The invitations they sent go with them.
    onSuccess: () => refresh(...teamOf(actorId(), org)),
  });
}
export function useLeaveOrganization(org: string) {
  const { actorId, refresh } = useCache();
  return useMutation({
    mutationFn: () => done(leaveOrganization(org)),
    // The page of it closes first, or it would say it is gone.
    onSuccess: () => void refresh(organizationKeys.list(actorId())),
  });
}

/** The person of the team who uses an e-mail. The list only has their IDs. */
export const useFindMember = (org: string) =>
  useMutation({
    mutationFn: (email: string) =>
      dataOf(getOrganizationMemberByEmail(org, encodeURIComponent(email))),
  });
