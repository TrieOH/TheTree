import { createFileRoute } from "@tanstack/react-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-react";
import { useAuthRequest } from "#/features/auths/hooks/use-auth-request";
import {
  INCOMPLETE_LINK,
  tokenSearchSchema,
} from "#/features/auths/lib/token-search";
import { AuthActionForm } from "#/features/auths/ui/auth-action-form";

export const Route = createFileRoute("/auth_/verify")({
  validateSearch: (search) => tokenSearchSchema.parse(search),
  component: VerifyEmailPage,
});

function VerifyEmailPage() {
  const { auth } = useAuth();
  const { token } = Route.useSearch();
  const request = useAuthRequest("Success. You can sign in now.");
  return (
    <AuthActionForm
      title="Verify your email"
      description="Confirm that this email address is yours."
      action="Verify email"
      disabled={!token || request.busy || request.done}
      message={token ? request.message : INCOMPLETE_LINK}
      onSubmit={() => token && request.send(() => auth.verifyEmail(token))}
    />
  );
}
