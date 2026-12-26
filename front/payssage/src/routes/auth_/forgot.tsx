import { createFileRoute } from "@tanstack/react-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-react";
import { useAuthRequest } from "#/features/auths/hooks/use-auth-request";
import { AuthActionForm } from "#/features/auths/ui/auth-action-form";
import { FormField } from "#/shared/ui/form/form-field";

export const Route = createFileRoute("/auth_/forgot")({
  component: ForgotPasswordPage,
});

function ForgotPasswordPage() {
  const { auth } = useAuth();
  const request = useAuthRequest("Check your inbox if the account exists.");
  return (
    <AuthActionForm
      title="Forgot your password?"
      description="Enter your email and we'll send you a link to choose a new one."
      action="Send reset link"
      disabled={request.busy}
      message={request.message}
      onSubmit={(data) =>
        request.send(() => auth.sendForgotPassword(String(data.get("email"))))
      }
    >
      <FormField
        label="Email"
        type="email"
        name="email"
        autoComplete="email"
        required
      />
    </AuthActionForm>
  );
}
