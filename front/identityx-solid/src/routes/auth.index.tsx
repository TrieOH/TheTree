import { createFileRoute, Link } from "@tanstack/solid-router";
import { ModernAuth, useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { buttonVariants, cn, toast } from "@trieoh/ui-solid";
import ArrowLeft from "~icons/lucide/arrow-left";
import { createEffect } from "solid-js";
import { Mark } from "@/features/home/Brand";
import { AuthBackground } from "@/features/auth/Background";
import { rememberDestination } from "@/features/auth/returnTo";

export const Route = createFileRoute("/auth/")({ component: AuthPage });

function AuthPage() {
  const navigate = Route.useNavigate();
  const search = Route.useSearch();

  createEffect(() => search().redirect, rememberDestination);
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
    <ModernAuth
      compact={search().compact}
      class={search().compact ? "max-w-96" : undefined}
      card={search().card}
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
  );
}
