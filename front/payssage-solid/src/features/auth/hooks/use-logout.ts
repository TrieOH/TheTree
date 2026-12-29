import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useMutation, useQueryClient } from "@trieoh/front-core-solid";
import { act, ask } from "@/shared/lib/act";

export function useLogout() {
  const { auth } = useAuth();
  const client = useQueryClient();
  const leave = useMutation({
    mutationFn: async () => {
      const result = await auth.logout();
      if (!result.success) throw result;
    },
  });
  const logout = () =>
    act(
      ask(
        () => leave.mutateAsync(),
        () => "Não foi possível sair. Tente novamente.",
      ),
      { after: () => client.clear() },
    );
  return { busy: () => leave.result().isPending, logout };
}
