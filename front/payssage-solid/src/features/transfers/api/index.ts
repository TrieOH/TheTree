import {
  acceptTransfer,
  endTransfer,
  listMyTransfers,
  offerOrganization,
  offerWallet,
} from "@trieoh/payssage-api";
import type { OfferWalletBody, Transfer } from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import { dataOf, done, itemsOf, type Signal } from "@/shared/lib/api-response";
import { put, without } from "@/shared/lib/cached-list";
import { LIVE } from "@/shared/lib/query-client";
import {
  organizationKeys,
  transactionKeys,
  transferKeys,
  walletKeys,
} from "@/shared/lib/query-keys";
import { useCache } from "@/shared/lib/use-cache";

/** The offers that nobody answered yet: the ones to the person, and by them. */
export function useOpenTransfers(needed: () => boolean = () => true) {
  const { auth } = useAuth();
  return useQuery(() => ({
    queryKey: transferKeys.list(auth.profile()?.id),
    enabled: needed(),
    staleTime: LIVE,
    queryFn: ({ signal }: Signal) => itemsOf(listMyTransfers({ signal })),
  }));
}

function useOffer<Input>(
  send: (input: Input) => ReturnType<typeof offerWallet>,
) {
  const { actorId, edit } = useCache();
  return useMutation({
    mutationFn: (input: Input) => dataOf(send(input)),
    onSuccess: (offer) => edit(transferKeys.list(actorId()), put(offer)),
  });
}
export const useOfferWallet = (walletId: string) =>
  useOffer((to: OfferWalletBody) => offerWallet(walletId, to));
export const useOfferOrganization = (org: string) =>
  useOffer((memberId: string) =>
    offerOrganization(org, { member_id: memberId }),
  );

/** Accepts an offer, or ends it: declined by one side, taken back by the other. */
export function useTransferResponse() {
  const { actorId, edit, refresh } = useCache();
  return useMutation({
    mutationFn: ({ id, accept }: { id: string; accept: boolean }) =>
      done(accept ? acceptTransfer(id) : endTransfer(id)),
    onSuccess: async (_, { id, accept }) => {
      await edit(transferKeys.list(actorId()), without<Transfer>(id));
      // It brings a wallet, or an organization with its own and its people.
      if (accept)
        await refresh(
          walletKeys.all,
          organizationKeys.all,
          transactionKeys.every(actorId()),
        );
    },
    // The other side may have answered first.
    onError: () => void refresh(transferKeys.all),
  });
}
