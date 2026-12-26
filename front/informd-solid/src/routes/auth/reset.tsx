import { createFileRoute } from "@tanstack/solid-router";
import { Heading, ModernResetPassword } from "@trieoh/identityx-sdk-ts-solid";
import { authTokenSearchSchema } from "@/features/auths/model/search";
import {
  AuthActionPage,
  authActionFailed,
} from "@/features/auths/ui/auth-action-page";

export const Route = createFileRoute("/auth/reset")({
  validateSearch: authTokenSearchSchema,
  component: ResetPasswordPage,
});

function ResetPasswordPage() {
  const search = Route.useSearch();
  return (
    <AuthActionPage token={search().token}>
      {(token) => (
        <div>
          <Heading
            compact={false}
            title="Reset your password"
            subtitle="Choose a new password for your account."
          />
          <ModernResetPassword token={token} onFailed={authActionFailed} />
        </div>
      )}
    </AuthActionPage>
  );
}
