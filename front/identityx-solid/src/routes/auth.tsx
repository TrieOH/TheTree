import { ThemeToggle } from "@/features/ThemeToggle";
import { createFileRoute, Link } from "@tanstack/solid-router";
import { ModernAuth, useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { buttonVariants, cn, toast } from "@trieoh/ui-solid";
import ArrowLeft from "~icons/lucide/arrow-left";
import { createEffect } from "solid-js";
import { Mark } from "@/features/home/Brand";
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

function safeDestination(value: unknown) {
  if (typeof value !== "string" || !value.startsWith("/")) return;
  try {
    const url = new URL(value, "https://identity.invalid");
    if (
      url.origin === "https://identity.invalid" &&
      !url.pathname.startsWith("//") &&
      !/^\/auth(?:\/|$)/i.test(url.pathname)
    )
      return url.pathname + url.search + url.hash;
  } catch {
    return;
  }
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
  const navigate = Route.useNavigate();
  const search = Route.useSearch();

  const { isAuthenticated, isInitializing } = useAuth();
  createEffect(
    () => !isInitializing() && isAuthenticated(),
    (signedIn) => {
      if (!signedIn) return;
      const destination = search().redirect;
      if (destination) window.location.replace(destination);
      else void navigate({ to: "/", replace: true });
    },
  );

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
      <ModernAuth
        compact={search().compact}
        class={search().compact ? "max-w-96" : undefined}
        card={search().card}
        components={authComponents}
        align="top"
        backLinkPosition="form"
        backLink={
          <Link
            to="/"
            class={cn(
              buttonVariants({ variant: "ghost", size: "sm" }),
              "-ml-2 text-muted-foreground",
            )}
          >
            <ArrowLeft width={16} height={16} aria-hidden="true" /> Voltar
          </Link>
        }
        background={search().compact ? false : <AuthBackground />}
        icon={
          <div class="mb-4 flex justify-center text-foreground">
            <Mark class="h-9 w-auto" />
          </div>
        }
        initialView="signin"
        onSignUpSuccess={(message) => {
          toast.success(message || "Conta criada com sucesso.");
          return Promise.resolve();
        }}
        onFailed={(message, trace) => {
          // The trace is for logs, not for people: show the message only.
          if (trace?.length) console.error(message, trace);
          toast.error(message);
          return Promise.resolve();
        }}
      />
    </main>
  );
}
