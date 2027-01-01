import { closeAccountMutation, previewClosingQuery } from "@gen/queries";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import {
  useMutation,
  useQuery,
  useQueryClient,
} from "@trieoh/front-core-solid";
import { everyTime, send } from "@/shared/lib/queries";

/** What goes with the account, and what has to be settled first. */
export const useClosingPreview = () =>
  useQuery({ ...previewClosingQuery(), ...everyTime });

export function useCloseAccount() {
  const { auth } = useAuth();
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => send(closeAccountMutation, undefined),
    // IdentityX already ended the sessions, so this only forgets the one here.
    onSuccess: async () => {
      await auth.logout().catch(() => undefined);
      client.clear();
    },
  });
}
