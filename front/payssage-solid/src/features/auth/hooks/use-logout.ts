import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQueryClient } from "@trieoh/front-core-solid";
import { toast } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";

export function useLogout() {
  const { auth } = useAuth();
  const client = useQueryClient();
  const [busy, setBusy] = createSignal(false);
  async function logout() {
    setBusy(true);
    try {
      const result = await auth.logout();
      if (!result.success) throw new Error();
      client.clear();
    } catch {
      toast.error("Não foi possível sair. Tente novamente.");
    } finally {
      setBusy(false);
    }
  }
  return { busy, logout };
}
