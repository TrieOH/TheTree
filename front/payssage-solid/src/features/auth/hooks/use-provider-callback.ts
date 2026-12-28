import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { createSignal, onSettled } from "solid-js";
import type { callbackSearchSchema, decodeProvider } from "../model/search";

type Callback = ReturnType<typeof callbackSearchSchema.parse> & {
  provider: ReturnType<typeof decodeProvider>;
};

export function useProviderCallback(input: () => Callback) {
  const { auth } = useAuth();
  const [failed, setFailed] = createSignal(false);

  async function complete() {
    const { provider, code, state } = input();
    if (!code || !state) return setFailed(true);
    const result = await auth
      .completeProviderLogin(provider, code, state)
      .catch(() => null);
    if (result?.success) window.location.replace("/admin");
    else setFailed(true);
  }

  onSettled(() => void complete());
  return failed;
}
