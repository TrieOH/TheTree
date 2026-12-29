import {
  acceptTransferMutation,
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
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import { put, without } from "@/shared/lib/cached-list";
import { send } from "@/shared/lib/queries";
import { LIVE } from "@/shared/lib/query-client";
import { useCache } from "@/shared/lib/use-cache";

/** The offers that nobody answered yet: the ones to the person, and by them. */
export const useOpenTransfers = (needed: () => boolean = () => true) =>
  useQuery(() => ({
    ...listMyTransfersQuery(),
    enabled: needed(),
    staleTime: LIVE,
  }));

function useOffer<Input>(offer: (input: Input) => Promise<Transfer>) {
  const { edit } = useCache();
  return useMutation({
    mutationFn: offer,
    onSuccess: (sent: Transfer) => edit(listMyTransfersQuery(), put(sent)),
  });
}
export const useOfferWallet = (walletId: string) =>
  useOffer((data: OfferWalletBody) =>
    send(offerWalletMutation, { walletId, data }),
  );
export const useOfferOrganization = (organizationId: string) =>
  useOffer((memberId: string) =>
    send(offerOrganizationMutation, {
      organizationId,
      data: { member_id: memberId },
    }),
  );

/** Accepts an offer, or ends it: declined by one side, taken back by the other. */
export function useTransferResponse() {
  const { edit, refresh } = useCache();
  return useMutation({
    mutationFn: ({ id, accept }: { id: string; accept: boolean }) =>
      send(accept ? acceptTransferMutation : endTransferMutation, {
        transferId: id,
      }),
    onSuccess: async (_, { id, accept }) => {
      await edit(listMyTransfersQuery(), without(id));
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
