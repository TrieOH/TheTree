import { createFileRoute } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { toast } from "@trieoh/ui-solid";
import { onSettled } from "solid-js";
import { takeDestination } from "@/features/auth/returnTo";

export const Route = createFileRoute("/auth/$provider/callback")({
  component: CallbackPage,
});

function CallbackPage() {
  const params = Route.useParams();
  const navigate = Route.useNavigate();
  const { auth } = useAuth();
  async function complete() {
    const { provider } = params();
    const query = new URLSearchParams(window.location.search);
    const code = query.get("code");
    const state = query.get("state");
    const destination = takeDestination();
    if ((provider === "google" || provider === "github") && code && state) {
      try {
        const result = await auth.completeProviderLogin(provider, code, state);
        if (result.success) {
          window.location.replace(destination ?? "/");
          return;
        }
      } catch {
        // Do not include the callback URL or credentials in the error.
      }
    }
    toast.error("Não foi possível concluir o login.");
    await navigate({
      to: "/auth",
      search: { redirect: destination },
      replace: true,
    });
  }
  onSettled(() => void complete());
  return (
    <p class="grid min-h-svh place-items-center" role="status">
      Entrando…
    </p>
  );
}
