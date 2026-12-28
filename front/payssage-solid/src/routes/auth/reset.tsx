import { createFileRoute, Link } from "@tanstack/solid-router";
import { ModernResetPassword } from "@trieoh/identityx-sdk-ts-solid";
import { toast } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { authTokenSearchSchema } from "@/features/auth/model/search";

export const Route = createFileRoute("/auth/reset")({
  validateSearch: authTokenSearchSchema,
  component: Reset,
});

function Reset() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const login = () => navigate({ to: "/auth", replace: true });
  return (
    <Show
      when={search().token}
      fallback={
        <Link class="text-ink underline" to="/auth/forgot-password">
          Link incompleto. Solicitar outro e-mail
        </Link>
      }
    >
      {(token) => (
        <>
          <h1 class="mb-6 text-2xl font-semibold">Redefinir senha</h1>
          <ModernResetPassword
            token={token()}
            signInRedirect={login}
            onSuccess={async () => {
              toast.success("Senha redefinida.");
              await login();
            }}
            onFailed={async (message) => {
              toast.error(message);
            }}
          />
        </>
      )}
    </Show>
  );
}
