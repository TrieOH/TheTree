import { createFileRoute, Link } from "@tanstack/solid-router";
import {
  ModernForgotPassword,
  ModernResetPassword,
} from "@trieoh/identityx-sdk-ts-solid";
import { toast } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import Unlink from "~icons/lucide/unlink";
import { authTokenSearchSchema } from "@/features/auth/model/search";
import {
  authFailed,
  AuthStep,
  BackToSignIn,
} from "@/features/auth/ui/AuthStep";

export const Route = createFileRoute("/auth/reset")({
  validateSearch: authTokenSearchSchema,
  component: Reset,
});

function Reset() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  return (
    <Show
      when={search().token}
      fallback={
        <AuthStep
          icon={<Unlink />}
          title="Este link está incompleto"
          description="Ele pode ter sido cortado ao copiar do e-mail. Peça outro abaixo."
        >
          <ModernForgotPassword onFailed={authFailed} />
          <BackToSignIn />
        </AuthStep>
      }
    >
      {(token) => (
        <AuthStep
          title="Redefinir senha"
          description="Escolha uma senha com pelo menos 8 caracteres."
        >
          <ModernResetPassword
            token={token()}
            onSuccess={async () => {
              toast.success("Senha redefinida.");
              await navigate({ to: "/auth", replace: true });
            }}
            onFailed={authFailed}
          />
          <p class="mt-5 text-center text-sm text-muted-foreground">
            O link não funcionou?{" "}
            <Link
              to="/auth/forgot-password"
              class="font-medium text-ink hover:underline"
            >
              Pedir outro
            </Link>
          </p>
        </AuthStep>
      )}
    </Show>
  );
}
