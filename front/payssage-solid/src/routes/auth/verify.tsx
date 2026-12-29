import { createFileRoute, Link } from "@tanstack/solid-router";
import {
  ModernVerifyEmail,
  ModernResendVerification,
  useAuth,
} from "@trieoh/identityx-sdk-ts-solid";
import { createSignal, Show } from "solid-js";
import { authTokenSearchSchema } from "@/features/auth/model/search";
import {
  authFailed,
  AuthStep,
  BackToSignIn,
} from "@/features/auth/ui/AuthStep";

export const Route = createFileRoute("/auth/verify")({
  validateSearch: authTokenSearchSchema,
  component: Verify,
});

function Verify() {
  const search = Route.useSearch();
  const { auth, isAuthenticated } = useAuth();
  const [failed, setFailed] = createSignal(false);
  return (
    <Show
      when={search().token}
      fallback={
        <AuthStep
          title="Confirmar e-mail"
          description="Receba outro link de confirmação."
        >
          <ModernResendVerification onFailed={authFailed} />
          <BackToSignIn />
        </AuthStep>
      }
    >
      {(token) => (
        <>
          <ModernVerifyEmail
            token={token()}
            onSuccess={async () => {
              setFailed(false);
              if (isAuthenticated())
                await auth.refresh().catch(() => undefined);
            }}
            onFailed={async () => {
              setFailed(true);
            }}
          />
          <Link
            to={failed() ? "/auth/verify" : "/auth"}
            search={{}}
            class="mx-auto mt-5 block w-fit text-sm font-medium text-ink hover:underline"
          >
            {failed() ? "Pedir outro link" : "Continuar"}
          </Link>
        </>
      )}
    </Show>
  );
}
