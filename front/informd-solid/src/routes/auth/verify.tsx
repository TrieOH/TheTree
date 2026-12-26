import { createFileRoute } from "@tanstack/solid-router";
import { ModernVerifyEmail } from "@trieoh/identityx-sdk-ts-solid";
import { authTokenSearchSchema } from "@/features/auths/model/search";
import { AuthActionPage } from "@/features/auths/ui/auth-action-page";

export const Route = createFileRoute("/auth/verify")({
  validateSearch: authTokenSearchSchema,
  component: VerifyEmailPage,
});

function VerifyEmailPage() {
  const search = Route.useSearch();
  return (
    <AuthActionPage token={search().token}>
      {(token) => <ModernVerifyEmail token={token} />}
    </AuthActionPage>
  );
}
