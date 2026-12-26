import { redirect } from "@tanstack/solid-router";
import { authStore } from "@trieoh/identityx-sdk-ts";

// Reuse the SDK's in-flight restore before starting any protected loaders.
function waitForSession() {
  return new Promise<void>((resolve) => {
    const unsubscribe = authStore.subscribe(() => {
      if (authStore.getSnapshot().isInitializing) return;
      unsubscribe();
      resolve();
    });
  });
}

export async function requireAdminSession({ location }: { location: { href: string } }) {
  if (typeof window === "undefined") return;
  if (authStore.getSnapshot().isInitializing) await waitForSession();
  if (!authStore.getSnapshot().isAuthenticated) {
    throw redirect({
      to: "/auth",
      search: { redirect: location.href },
      replace: true,
    });
  }
}
