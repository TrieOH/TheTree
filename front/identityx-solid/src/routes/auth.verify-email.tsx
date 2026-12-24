import { createFileRoute } from "@tanstack/solid-router";
import { ModernVerifyEmail } from "@trieoh/identityx-sdk-ts-solid";
import { Callout } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { AuthActionShell } from "@/features/auth/ui/ActionShell";
import { authTokenSearchSchema } from "@/features/auth/model/search";

export const Route = createFileRoute("/auth/verify-email")({
  validateSearch: authTokenSearchSchema,
  component: VerifyEmailPage,
});

function VerifyEmailPage() {
  const search = Route.useSearch();
  return (
    <AuthActionShell>
      <Show
        when={search().token}
        fallback={
          <Callout tone="destructive">Invalid or incomplete link.</Callout>
        }
      >
        {(token) => <ModernVerifyEmail token={token()} />}
      </Show>
    </AuthActionShell>
  );
}
