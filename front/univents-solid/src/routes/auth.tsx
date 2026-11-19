import { createFileRoute } from "@tanstack/solid-router";
import { ModernAuth, useAuth } from "@trieoh/identityx-sdk-ts-solid";
import {
  readAuthReturnTo,
  storeAuthReturnTo,
} from "@/features/auths/lib/auth-path";
import { Schema, createSchema } from "@/shared/lib/effect-schema";
import Logo from "@/shared/ui/Logo";
import { toast } from "@/shared/ui/toast";
import { useSessionActions } from "@/features/auths/hooks/use-session-actions";
import { requireGuest } from "@/features/auths/lib/route-guard";

const authSearchSchema = createSchema(
  Schema.Struct({
    redirect: Schema.optional(Schema.String),
  }),
);

export const Route = createFileRoute("/auth")({
  head: () => ({ meta: [{ title: "Entrar - Univents" }] }),
  validateSearch: authSearchSchema,
  beforeLoad: ({ context, location, search }) => {
    storeAuthReturnTo(localStorage, search.redirect || location.href);
    requireGuest({ context, location });
  },
  staticData: { ownsMain: true },
  component: AuthPage,
});

function AuthPage() {
  const { auth } = useAuth();
  const { completeLogin } = useSessionActions();

  const handleLoginSuccess = async () => {
    const defaultDestination = "/profile";
    const destination = readAuthReturnTo(localStorage) || defaultDestination;

    await completeLogin(destination);

    if (
      destination === defaultDestination ||
      destination.startsWith("/profile")
    ) {
      if (!auth.profile()?.verified_at) {
        toast({
          type: "error",
          message: "Seu e-mail ainda não foi verificado.",
        });
      }
    }
  };

  const handleSignUpSuccess = async (message?: string) => {
    toast.success(message || "Conta criada com sucesso!");
  };

  const handleFailure = async (message: string, trace?: string[]) => {
    toast.error(trace?.length ? `${message}\n${trace.join("\n")}` : message);
  };

  return (
    <div class="relative [&>main]:py-16 [&>main]:pt-52 md:[&>main]:pt-56 [&>main]:pb-28">
      <div class="absolute left-1/2 top-16 md:top-20 z-20 w-32 md:w-40 -translate-x-1/2">
        <Logo
          home
          variant="complete"
          priority
          imgClassName="h-auto max-h-16 md:max-h-20"
        />
      </div>

      <ModernAuth
        initialView="signin"
        onLoginSuccess={handleLoginSuccess}
        onSignUpSuccess={handleSignUpSuccess}
        onFailed={handleFailure}
      />
    </div>
  );
}
