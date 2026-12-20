import { redirect } from "@tanstack/solid-router";
import type { RouterSession } from "@trieoh/front-core-solid";

type GuardArgs = {
  context: { session?: RouterSession };
  location: { href: string; pathname: string; search: Record<string, unknown> };
};

/** Signed-out visitors go to the sign-in page, which brings them back after. */
export function requireAuth({ context, location }: GuardArgs) {
  if (context.session?.isAuthenticated !== true) {
    throw redirect({ to: "/", search: { redirect: location.href } });
  }
}

/** Signed-in users skip the sign-in page: back where they came from, or the admin. */
export function requireGuest({ context, location }: GuardArgs) {
  if (context.session?.isAuthenticated === true) {
    const target = location.search.redirect;
    const safe =
      typeof target === "string" && target.startsWith("/") && !target.startsWith("//")
        ? target
        : "/admin";
    throw redirect({ href: safe });
  }
}
