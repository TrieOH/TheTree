import { createFileRoute } from "@tanstack/solid-router";
import {
  AuthUIProvider,
  ModernConfirmEmailChange,
} from "@trieoh/identityx-sdk-ts-solid";
import { AuthActionPage } from "@/features/auths/ui/AuthActionPage";
import { toast } from "@/shared/ui/toast";

export const Route = createFileRoute("/confirm-email-change")({
  staticData: { ownsMain: true },
  component: ConfirmEmailChangePage,
});

function ConfirmEmailChangePage() {
  const token = new URLSearchParams(window.location.search).get("token");
  const navigate = Route.useNavigate();
  return (
    <AuthUIProvider locale="pt-BR">
      <AuthActionPage
        title="Confirmar alteração de e-mail"
        description="Confirme os dois endereços, antigo e novo, para concluir a alteração. Depois, entre novamente."
      >
        <ModernConfirmEmailChange
          token={token}
          onFailed={async (message) => {
            toast.error(message);
          }}
          signInRedirect={() =>
            void navigate({ to: "/auth", search: { redirect: "" } })
          }
        />
      </AuthActionPage>
    </AuthUIProvider>
  );
}
