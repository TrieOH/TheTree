import { createFileRoute, Link } from "@tanstack/solid-router";
import {
  ModernVerifyEmail,
  ModernResendVerification,
  useAuth,
} from "@trieoh/identityx-sdk-ts-solid";
import { Show } from "solid-js";
import { authTokenSearchSchema } from "@/features/auth/model/search";

export const Route = createFileRoute("/auth/verify")({
  validateSearch: authTokenSearchSchema,
  component: Verify,
});
function Verify() {
  const search = Route.useSearch();
  const { auth, isAuthenticated } = useAuth();
  return (
    <>
      <Show
        when={search().token}
        fallback={
          <>
            <h1 class="mb-6 text-2xl font-semibold">Reenviar verificação</h1>
            <ModernResendVerification />
          </>
        }
      >
        {(token) => (
          <ModernVerifyEmail
            token={token()}
            onSuccess={async () => {
              if (isAuthenticated())
                await auth.refresh().catch(() => undefined);
            }}
          />
        )}
      </Show>
      <Link
        to="/auth"
        class="mt-6 block text-center text-sm text-ink underline"
      >
        Continuar
      </Link>
    </>
  );
}
