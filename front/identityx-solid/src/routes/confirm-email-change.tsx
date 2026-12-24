import { createFileRoute } from "@tanstack/solid-router";
import {
  AuthUIProvider,
  ModernConfirmEmailChange,
} from "@trieoh/identityx-sdk-ts-solid";
import { PageHeader } from "@trieoh/ui-solid";
import {
  authActionFailed,
  AuthActionShell,
} from "@/features/auth/ui/ActionShell";

export const Route = createFileRoute("/confirm-email-change")({
  component: ConfirmEmailChangePage,
});

function ConfirmEmailChangePage() {
  const token = new URLSearchParams(window.location.search).get("token");
  return (
    <main id="main-content" lang="en" class="ix bg-background text-foreground">
      <AuthUIProvider locale="en">
        <AuthActionShell>
          <PageHeader
            title="Confirm email change"
            description="Confirm both the old and new addresses to complete the change. You’ll then need to sign in again."
          />
          <ModernConfirmEmailChange
            token={token}
            onFailed={authActionFailed}
          />
        </AuthActionShell>
      </AuthUIProvider>
    </main>
  );
}
