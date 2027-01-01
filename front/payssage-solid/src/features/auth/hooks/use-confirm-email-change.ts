import { useMutation, useQueryClient } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { createSignal } from "solid-js";
import { emailConfirmation } from "@/features/account/model/security";
import { problemId } from "@/shared/lib/api-response";
import { authFailed } from "../ui/AuthStep";

/** Why a link can't be used anymore, by the API's own name for it. */
const deadLinks: Record<string, string> = {
  "invalid-email-change-token":
    "Ele já foi usado, ou você pediu outra troca depois. Use o e-mail mais recente.",
  "email-change-expired": "Ele valia por 24 horas. Peça a troca de novo.",
  "email-change-already-completed": "Esta troca de e-mail já foi concluída.",
  "email-taken-for-scope": "Outra conta já usa o endereço novo.",
};

const deadLink = (problem: unknown) => deadLinks[problemId(problem) ?? ""];

export function useConfirmEmailChange() {
  const { auth, isAuthenticated } = useAuth();
  const client = useQueryClient();
  const [leaving, setLeaving] = createSignal(false);
  const confirmation = useMutation({
    mutationFn: async (token: string) => {
      const result = await auth.confirmEmailChange(token);
      if (!result.success) throw result;
      return emailConfirmation.parse(result.data);
    },
  });
  const confirm = (token: string) =>
    confirmation.mutateAsync(token).catch((problem) => {
      if (!deadLink(problem))
        return authFailed("Não foi possível confirmar. Tente de novo.");
    });
  /**
   * IdentityX ended every session with the change, so the one kept here is of
   * no use. It only goes now because the page starts over without it.
   */
  async function signIn() {
    setLeaving(true);
    if (isAuthenticated()) await auth.logout().catch(() => undefined);
    client.clear();
    window.location.replace("/auth");
  }
  return {
    isAuthenticated,
    pending: () => leaving() || confirmation.result().isPending,
    answer: () => confirmation.result().data,
    /** Why the link can't be used, when that is the problem. */
    dead: () => deadLink(confirmation.result().error),
    confirm,
    signIn,
  };
}
