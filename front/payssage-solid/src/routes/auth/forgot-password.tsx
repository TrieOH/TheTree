import { createFileRoute } from "@tanstack/solid-router";
import { ModernForgotPassword } from "@trieoh/identityx-sdk-ts-solid";

export const Route = createFileRoute("/auth/forgot-password")({
  component: Forgot,
});
function Forgot() {
  const navigate = Route.useNavigate();
  return (
    <>
      <h1 class="mb-6 text-2xl font-semibold">Recuperar senha</h1>
      <ModernForgotPassword
        signInRedirect={() => void navigate({ to: "/auth" })}
      />
    </>
  );
}
