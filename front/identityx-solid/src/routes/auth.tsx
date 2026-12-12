import { ThemeToggle } from "@/features/ThemeToggle";
import { createFileRoute, Outlet } from "@tanstack/solid-router";
import { AuthUIProvider } from "@trieoh/identityx-sdk-ts-solid";
import { cn } from "@trieoh/ui-solid";
import { safeDestination } from "@/features/auth/returnTo";
import { AuthBackground } from "@/features/auth/Background";
import { authComponents } from "@/features/auth/ui";

type AuthSearch = { compact?: boolean; card?: boolean; redirect?: string };

// The router JSON-parses search values, so `?card=false` arrives as the boolean
// `false`, not the string "false". `?card` alone arrives as an empty string.
function flag(value: unknown) {
  return (
    value !== undefined && value !== false && value !== "false" && value !== 0
  );
}

export const Route = createFileRoute("/auth")({
  head: () => ({ meta: [{ title: "Entrar - IdentityX" }] }),
  // `?compact`: email-first form, no page chrome. `?card`: wrap the form in a card.
  validateSearch: (search: {
    compact?: unknown;
    card?: unknown;
    redirect?: unknown;
  }): AuthSearch => ({
    redirect: safeDestination(search.redirect),
    compact: flag(search.compact) || undefined,
    card: flag(search.card) || undefined,
  }),
  component: AuthPage,
});

function AuthPage() {
  const search = Route.useSearch();
  return (
    <main
      id="main-content"
      lang="pt-BR"
      class={cn(
        "ix relative isolate bg-background font-body text-base tracking-[-0.018em] text-foreground",
        search().compact && "grid min-h-svh place-items-center px-5 py-16",
      )}
    >
      {search().compact && <AuthBackground />}
      <div class="absolute top-4 right-4 z-20">
        <ThemeToggle label="Alternar tema" />
      </div>
      <AuthUIProvider compact={search().compact} components={authComponents}>
        <Outlet />
      </AuthUIProvider>
    </main>
  );
}
