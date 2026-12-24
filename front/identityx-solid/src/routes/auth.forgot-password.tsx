import { createFileRoute } from "@tanstack/solid-router";
import { ModernForgotPassword } from "@trieoh/identityx-sdk-ts-solid";
import { PageHeader } from "@trieoh/ui-solid";
import { authActionFailed, AuthActionShell } from "@/features/auth/ui/ActionShell";

export const Route = createFileRoute("/auth/forgot-password")({
  component: ForgotPasswordPage,
});

function ForgotPasswordPage() {
  return (
    <AuthActionShell>
      <PageHeader title="Forgot your password?" />
      <ModernForgotPassword onFailed={authActionFailed} />
    </AuthActionShell>
  );
}
