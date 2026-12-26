import { createFileRoute, Link, useSearch } from "@tanstack/react-router";
import { useSignUpDocuments } from "@trieoh/front-core-react";
import { SignIn, SignUp } from "@trieoh/identityx-sdk-ts-react";
import { motion } from "motion/react";
import { useState } from "react";
import { toast } from "sonner";
import z from "zod";
import { env } from "#/env";
import { useAuthActions } from "#/features/auths/hooks/use-auth-actions";
import { requireGuest } from "#/features/auths/lib/route-guard";
import { accountRequest } from "#/integrations/auth/adapter";
import { Button, buttonVariants } from "#/shared/ui/shadcn/button";

const authSearchSchema = z.object({
  redirect: z.string().optional().catch(""),
});

export const Route = createFileRoute("/auth")({
  validateSearch: (search) => authSearchSchema.parse(search),
  beforeLoad: (ctx) => {
    requireGuest(ctx);
  },
  component: App,
});

function App() {
  const signup = useSignUpDocuments(
    accountRequest,
    env.VITE_TRIEOH_AUTH_PROJECT_ID,
  );
  const [isLogin, setIsLogin] = useState(true);

  const search = useSearch({ from: "/auth" });
  const { handleLoginSuccess } = useAuthActions();

  const onLoginSuccess = async () => {
    await handleLoginSuccess(search.redirect);
  };

  const handleSignUpSuccess = async () => {
    setIsLogin(true);
    toast.success("Account successfully created!");
  };

  const handleFailure = async (message: string, trace?: string[]) => {
    const traceMsg = trace?.join("\n").replaceAll("trace: ", "");
    toast.warning(`Auth Failed: ${message}`, { description: traceMsg });
  };

  return (
    <motion.main
      key={isLogin ? "signin" : "signup"}
      initial={{ opacity: 0, scale: 0.8, y: 5 }}
      animate={{ opacity: 1, scale: 1, y: 0 }}
      transition={{ duration: 0.4, ease: "easeOut" }}
      className="flex h-screen items-center justify-center px-4 py-2"
    >
      {isLogin ? (
        <div className="flex flex-col items-center gap-4">
          <SignIn
            signUpRedirect={() => setIsLogin(false)}
            onSuccess={onLoginSuccess}
            onFailed={handleFailure}
          />
          <Link
            to="/auth/forgot"
            className={buttonVariants({ variant: "link" })}
          >
            Forgot password?
          </Link>
        </div>
      ) : signup.loading ? (
        <p role="status" className="text-muted-foreground text-sm">
          Loading legal documents…
        </p>
      ) : signup.error ? (
        <div className="space-y-3 rounded-xl border border-border bg-card p-6 text-center">
          <p role="alert" className="text-muted-foreground text-sm">
            Could not load the legal documents.
          </p>
          <Button variant="outline" onClick={signup.refresh}>
            Try again
          </Button>
        </div>
      ) : (
        <SignUp
          legalDocuments={signup.documents}
          onVersionOutdated={signup.refresh}
          loginRedirect={() => setIsLogin(true)}
          onSuccess={handleSignUpSuccess}
          onFailed={handleFailure}
        />
      )}
    </motion.main>
  );
}
