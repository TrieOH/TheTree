import { createFileRoute, useNavigate } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Show, createEffect, untrack } from "solid-js";

import { ResendVerificationForm } from "@/features/auths/ui/ResendVerificationForm";
import { VerifyEmailStatus } from "@/features/auths/ui/VerifyEmailStatus";
import { AuthActionPage } from "@/features/auths/ui/AuthActionPage";
import {
  clearAuthReturnTo,
  readAuthReturnTo,
  safeInternalReturnTo,
  storeAuthReturnTo,
} from "@/features/auths/lib/auth-path";
import { toast } from "@/shared/ui/toast";
import { Schema, createSchema } from "@/shared/lib/effect-schema";

const verifySearchSchema = createSchema(
  Schema.Struct({
    token: Schema.optional(Schema.String),
    returnTo: Schema.optional(Schema.String),
  }),
);

export const Route = createFileRoute("/auth_/verify")({
  validateSearch: (search) => {
    const parsed = verifySearchSchema.parse(search);
    return {
      token: parsed.token ?? "",
      returnTo: parsed.returnTo,
    };
  },
  head: () => ({ meta: [{ title: "Verificação de e-mail - Univents" }] }),
  staticData: { ownsMain: true },
  component: VerifyEmailPage,
});

function VerifyEmailPage() {
  const search = Route.useSearch();
  const navigate = useNavigate();
  const { auth, isAuthenticated } = useAuth();
  const destination = () =>
    safeInternalReturnTo(search().returnTo, readAuthReturnTo(localStorage));

  createEffect(
    () => search().returnTo,
    (returnTo) => {
      if (returnTo) storeAuthReturnTo(localStorage, returnTo);
    },
  );

  const handleSuccess = async (retried: boolean) => {
    const path = untrack(() => isAuthenticated() ? destination() : undefined);
    if (!path) return;
    const refreshed = await auth.refresh().catch(() => null);
    if (refreshed?.success) {
      clearAuthReturnTo(localStorage);
      if (!retried) toast.success("E-mail verificado com sucesso.");
      await navigate({ to: path, replace: true });
    }
  };

  return (
    <AuthActionPage>
      <Show
        when={search().token}
        keyed
        fallback={<ResendVerificationForm />}
      >
        {(currentToken) => (
          <VerifyEmailStatus
            token={currentToken}
            verify={auth.verifyEmail}
            onVerified={handleSuccess}
            redirectTo={destination()}
            returnTo={search().returnTo}
          />
        )}
      </Show>
    </AuthActionPage>
  );
}
