import { postIdentityLinkCallback } from "@trieoh/identityx-api";
import { createFileRoute } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { toast } from "@trieoh/ui-solid";
import { onSettled } from "solid-js";
import { takeDestination } from "@/features/auth/model/returnTo";
import { appQueryClient } from "@/shared/lib/query-client";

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
        const key = "identityx.link." + provider;
        if (sessionStorage.getItem(key) === state) {
          sessionStorage.removeItem(key);
          try {
            await postIdentityLinkCallback(provider, { code, state });
            toast.success("Login linked.");
          } catch {
            toast.error("Could not link this login.");
          }
          await navigate({ to: "/account", replace: true });
          return;
        }
        const result = await auth.completeProviderLogin(provider, code, state);
        if (result.success) {
          appQueryClient.clear();
          await navigate({ href: destination ?? "/admin/projects", replace: true });
          return;
        }
      } catch {
        // Do not include the callback URL or credentials in the error.
      }
    }
    toast.error("Could not complete sign-in.");
    await navigate({
      to: "/auth",
      search: { redirect: destination },
      replace: true,
    });
  }
  onSettled(() => void complete());
  return (
    <p class="grid min-h-svh place-items-center" role="status">
      Signing in…
    </p>
  );
}
