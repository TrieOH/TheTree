import { closeAccount, previewClosing } from "@trieoh/payssage-api";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import {
  useMutation,
  useQuery,
  useQueryClient,
} from "@trieoh/front-core-solid";
import { dataOf, done, type Signal } from "@/shared/lib/api-response";
import { previewKeys } from "@/shared/lib/query-keys";

/** What goes with the account, and what has to be settled first. */
export function useClosingPreview() {
  const { auth } = useAuth();
  return useQuery(() => ({
    queryKey: previewKeys.closing(auth.profile()?.id),
    staleTime: 0,
    gcTime: 0,
    queryFn: ({ signal }: Signal) => dataOf(previewClosing({ signal })),
  }));
}

export function useCloseAccount() {
  const { auth } = useAuth();
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => done(closeAccount()),
    // IdentityX already ended the sessions, so this only forgets the one here.
    onSuccess: async () => {
      await auth.logout().catch(() => undefined);
      client.clear();
    },
  });
}
