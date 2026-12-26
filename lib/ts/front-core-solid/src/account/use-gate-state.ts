import {
  currentBlock,
  subscribeBlock,
} from "@trieoh/front-core/auth/bff/client";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { createSignal, onCleanup } from "solid-js";
import { listen } from "../lib/listen";

/** Why IdentityX refuses this account, while it does. */
export function useBlock() {
  const [block, setBlock] = createSignal(currentBlock());
  onCleanup(subscribeBlock(() => setBlock(currentBlock())));
  return block;
}

/** The open path. The gate lives outside the router, so it follows the browser. */
export function usePathname(subscribe?: (update: () => void) => () => void) {
  const [pathname, setPathname] = createSignal(window.location.pathname);
  const update = () => {
    setPathname(window.location.pathname);
  };
  if (subscribe) onCleanup(subscribe(update));
  // Browsers without the Navigation API catch up on the next refused request.
  const { navigation } = window as { navigation?: EventTarget };
  listen(navigation, "currententrychange", update);
  listen(window, "popstate", update);
  return { pathname, update };
}

/** Whether the account still needs a password, from its profile or from a refused request. */
export function useRequiredPassword() {
  const { auth, isAuthenticated } = useAuth();
  const [refused, setRefused] = createSignal(false);
  const [saved, setSaved] = createSignal(false);

  listen(window, "identityx:password-required", () => {
    setSaved(false);
    setRefused(true);
  });

  const required = () =>
    !saved() &&
    (refused() ||
      (isAuthenticated() && auth.profile()?.has_password === false));

  function markSaved() {
    setSaved(true);
    setRefused(false);
  }

  return { required, markSaved };
}
