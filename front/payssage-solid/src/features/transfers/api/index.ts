import {
  acceptTransferMutation,
  change,
  endTransferMutation,
  listIntentsByProfileQuery,
  listInvitationsQuery,
  listMyInvitationsQuery,
  listMyTransfersQuery,
  listOrganizationMembersQuery,
  listOrganizationsQuery,
  listWalletsQuery,
  offerOrganizationMutation,
  offerWalletMutation,
} from "@gen/queries";
import type { OfferWalletBody, Transfer } from "@trieoh/payssage-api/schemas";
import {
  useMutation,
  useQuery,
  useQueryClient,
} from "@trieoh/front-core-solid";
import { put, without } from "@/shared/lib/cached-list";
import { LIVE } from "@/shared/lib/query-client";
import { useRefresh } from "@/shared/lib/use-refresh";

/** The offers that nobody answered yet: the ones to the person, and by them. */
export const useOpenTransfers = (needed: () => boolean = () => true) =>
  useQuery(() => ({
    ...listMyTransfersQuery(),
    enabled: needed(),
    staleTime: LIVE,
  }));

const offered = {
  update: (_: unknown, sent: Transfer) => [
    change(listMyTransfersQuery(), put(sent)),
  ],
};
export function useOfferWallet(walletId: string) {
  const { mutationFn } = offerWalletMutation(useQueryClient(), offered);
  return useMutation({
    mutationFn: (data: OfferWalletBody) => mutationFn({ walletId, data }),
  });
}
export function useOfferOrganization(organizationId: string) {
  const { mutationFn } = offerOrganizationMutation(useQueryClient(), offered);
  return useMutation({
    mutationFn: (memberId: string) =>
      mutationFn({ organizationId, data: { member_id: memberId } }),
  });
}

/** Accepts an offer, or ends it: declined by one side, taken back by the other. */
export function useTransferResponse() {
  const client = useQueryClient();
  const refresh = useRefresh();
  const answered = {
    update: ({ transferId }: { transferId: string }) => [
      change(listMyTransfersQuery(), without(transferId)),
    ],
  };
  const accepting = acceptTransferMutation(client, answered);
  const ending = endTransferMutation(client, answered);
  return useMutation({
    mutationFn: async ({ id, accept }: { id: string; accept: boolean }) => {
      const { mutationFn } = accept ? accepting : ending;
      await mutationFn({ transferId: id });
    },
    onSuccess: async (_, { accept }) => {
      // It brings a wallet, or an organization with its own and its people.
      if (accept)
        await refresh(
          listWalletsQuery,
          listOrganizationsQuery,
          listOrganizationMembersQuery,
          listInvitationsQuery,
          listMyInvitationsQuery,
          listIntentsByProfileQuery,
        );
    },
    // The other side may have answered first.
    onError: () => void refresh(listMyTransfersQuery),
  });
}
