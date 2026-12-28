import { redirect } from "@tanstack/solid-router";
import type { RouterSession } from "@trieoh/front-core-solid";

type GuardArgs = { context: { session?: RouterSession } };

export function requireAuth({ context }: GuardArgs) {
  if (!context.session?.isAuthenticated)
    throw redirect({ to: "/auth", replace: true });
}

export function requireGuest({ context }: GuardArgs) {
  if (context.session?.isAuthenticated)
    throw redirect({ to: "/admin", replace: true });
}
