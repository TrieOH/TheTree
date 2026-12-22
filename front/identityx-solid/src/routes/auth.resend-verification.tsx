import { createFileRoute } from "@tanstack/solid-router";
import { ModernResendVerification } from "@trieoh/identityx-sdk-ts-solid";
import { PageHeader } from "@trieoh/ui-solid";
import { authActionFailed, AuthActionShell } from "@/features/auth/ui/ActionShell";

export const Route = createFileRoute("/auth/resend-verification")({
  component: ResendVerificationPage,
});

function ResendVerificationPage() {
  return (
    <AuthActionShell>
      <PageHeader title="Resend verification email" />
      <ModernResendVerification onFailed={authActionFailed} />
    </AuthActionShell>
  );
}
