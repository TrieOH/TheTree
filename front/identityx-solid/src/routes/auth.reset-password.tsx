import { createFileRoute } from "@tanstack/solid-router";
import { ModernResetPassword } from "@trieoh/identityx-sdk-ts-solid";
import { Callout, PageHeader } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { authActionFailed, AuthActionShell } from "@/features/auth/ui/ActionShell";
import { authTokenSearchSchema } from "@/features/auth/model/search";

export const Route = createFileRoute("/auth/reset-password")({
  validateSearch: authTokenSearchSchema,
  component: ResetPasswordPage,
});

function ResetPasswordPage() {
  const search = Route.useSearch();
  return (
    <AuthActionShell>
      <Show
        when={search().token}
        fallback={
          <Callout tone="destructive">Invalid or incomplete link.</Callout>
        }
      >
        {(token) => (
          <>
            <PageHeader title="Reset password" />
            <ModernResetPassword token={token()} onFailed={authActionFailed} />
          </>
        )}
      </Show>
    </AuthActionShell>
  );
}
