import { createFileRoute } from "@tanstack/solid-router";
import { ModernSetup, useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { toast } from "@trieoh/ui-solid";
import { createSignal, onSettled, Show } from "solid-js";
import { authActionFailed, AuthActionShell } from "@/features/auth/ActionShell";

export const Route = createFileRoute("/auth/setup")({
  component: SetupPage,
});

function SetupPage() {
  const { auth } = useAuth();
  const navigate = Route.useNavigate();
  const [pending, setPending] = createSignal(false);
  onSettled(() => {
    void auth
      .isSetupDone()
      .then((result) => {
        // GET /auth/setup returns 204 only while setup is open.
        if (result.success) setPending(true);
        else void navigate({ to: "/auth", replace: true });
      })
      .catch(() => {
        toast.error("Could not check setup status.");
        void navigate({ to: "/auth", replace: true });
      });
  });

  return (
    <AuthActionShell>
      <Show when={pending()} fallback={<p role="status">Checking setup…</p>}>
        <ModernSetup
          onFailed={authActionFailed}
          onSuccess={() => navigate({ to: "/", replace: true })}
        />
      </Show>
    </AuthActionShell>
  );
}
