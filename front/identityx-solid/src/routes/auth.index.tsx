import { createFileRoute, Link } from "@tanstack/solid-router";
import { useSignUpDocuments } from "@trieoh/front-core-solid";
import { ModernAuth, useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { buttonVariants, cn, toast } from "@trieoh/ui-solid";
import ArrowLeft from "~icons/lucide/arrow-left";
import { createEffect, onCleanup, onSettled } from "solid-js";
import { Mark } from "@/features/home/Brand";
import { AuthBackground } from "@/features/auth/ui/Background";
import { rememberDestination } from "@/features/auth/model/returnTo";
import { legalUrls } from "@/shared/lib/legal-urls";

export const Route = createFileRoute("/auth/")({ component: AuthPage });

function AuthPage() {
  const navigate = Route.useNavigate();
  const search = Route.useSearch();

  createEffect(() => search().redirect, rememberDestination);
  const { auth, isAuthenticated, isInitializing } = useAuth();
  const signUp = useSignUpDocuments({ locale: "en", urls: legalUrls });
  let active = true;
  onCleanup(() => {
    active = false;
  });
  onSettled(() => {
    if (isAuthenticated()) return;
    void auth
      .isSetupDone()
      .then((result) => {
        if (active && result.success && !isAuthenticated()) {
          void navigate({
            to: "/auth/setup",
            search: { redirect: search().redirect },
            replace: true,
          });
        }
      })
      .catch(() => {
        /* Keep sign-in available during a status outage. */
      });
  });

  createEffect(
    () =>
      !isInitializing() && isAuthenticated()
        ? (search().redirect ?? "/admin/projects")
        : undefined,
    (destination) => {
      if (!destination) return;
      queueMicrotask(() => void navigate({ href: destination, replace: true }));
    },
  );

  return (
    <ModernAuth
      as="div"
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
          <ArrowLeft width={16} height={16} aria-hidden="true" /> Back
        </Link>
      }
      background={<AuthBackground />}
      icon={
        <div class="mb-4 flex justify-center text-foreground">
          <Link
            to="/"
            aria-label="IdentityX, go to home"
            class="rounded-md hover:text-accent focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
          >
            <Mark class="h-9 w-auto" />
          </Link>
        </div>
      }
      initialView={search().view ?? "signin"}
      legalDocumentsState={signUp.state()}
      legalDocuments={signUp.documents()}
      onLegalDocumentsChanged={signUp.refresh}
      onSignUpSuccess={() => {
        toast.success("Account created successfully.");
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
