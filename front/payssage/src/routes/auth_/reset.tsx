import { createFileRoute } from "@tanstack/react-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-react";
import { useAuthRequest } from "#/features/auths/hooks/use-auth-request";
import {
  INCOMPLETE_LINK,
  tokenSearchSchema,
} from "#/features/auths/lib/token-search";
import { AuthActionForm } from "#/features/auths/ui/auth-action-form";
import { FormField } from "#/shared/ui/form/form-field";

export const Route = createFileRoute("/auth_/reset")({
  validateSearch: (search) => tokenSearchSchema.parse(search),
  component: ResetPasswordPage,
});

function ResetPasswordPage() {
  const { auth } = useAuth();
  const { token } = Route.useSearch();
  const request = useAuthRequest("Success. You can sign in now.");
  const closed = !token || request.done;
  return (
    <AuthActionForm
      title="Reset your password"
      description="Choose a new password for your account."
      action="Reset password"
      disabled={closed || request.busy}
      message={token ? request.message : INCOMPLETE_LINK}
      onSubmit={(data) =>
        token &&
        request.send(() =>
          auth.resetPassword(token, String(data.get("password"))),
        )
      }
    >
      <FormField
        label="New password"
        hint="At least 8 characters."
        type="password"
        name="password"
        autoComplete="new-password"
        minLength={8}
        disabled={closed}
        required
      />
    </AuthActionForm>
  );
}
