import { assertDataResponse } from "@/shared/lib/api-response";
import { httpMessage } from "@/features/admin/shell/errors";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import {
  getIdentityLinkConnect,
  listLinkedIdentities,
  unlinkIdentity,
} from "@trieoh/identityx-api";
import type { SupportedOAuthProviders } from "@trieoh/identityx-api/schemas";
import { toast } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import { accountKeys } from "./query-keys";

export const linkProviders: SupportedOAuthProviders[] = ["google", "github"];

/** Starts the provider's link flow; the callback route finishes it. */
async function startLink(provider: SupportedOAuthProviders) {
  const r = await getIdentityLinkConnect(provider);
  assertDataResponse(r);
  const url = new URL(r.data.url);
  const state = url.searchParams.get("state");
  if (!state || url.protocol !== "https:") throw new Error();
  sessionStorage.setItem("identityx.link." + provider, state);
  location.assign(url.href);
}

export function useLinkedLogins() {
  const { auth } = useAuth();
  const linked = useQuery(() => ({
    queryKey: accountKeys.linkedIdentities(auth.profile()?.id),
    queryFn: async () => {
      const r = await listLinkedIdentities();
      assertDataResponse(r);
      return r.data.items;
    },
  }));
  const [busy, setBusy] = createSignal(false);

  async function unlink(provider: SupportedOAuthProviders) {
    if (!confirm("Unlink " + provider + "?")) return;
    await unlinkIdentity(provider);
    await linked().refetch();
  }

  async function toggle(provider: SupportedOAuthProviders, connected: boolean) {
    if (busy()) return;
    setBusy(true);
    try {
      await (connected ? unlink(provider) : startLink(provider));
    } catch (e) {
      toast.error(
        httpMessage(e) ??
          "Unable to change linked login. Keep at least one way to sign in.",
      );
    } finally {
      setBusy(false);
    }
  }

  return { linked, busy, toggle };
}
