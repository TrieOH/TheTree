import { createFileRoute } from "@tanstack/solid-router";
import { ModernForgotPassword } from "@trieoh/identityx-sdk-ts-solid";
import {
  authFailed,
  AuthStep,
  BackToSignIn,
} from "@/features/auth/ui/AuthStep";

export const Route = createFileRoute("/auth/forgot-password")({
  component: () => (
    <AuthStep
      title="Recuperar senha"
      description="Receba um link para criar outra senha."
    >
      <ModernForgotPassword onFailed={authFailed} />
      <BackToSignIn />
    </AuthStep>
  ),
});
