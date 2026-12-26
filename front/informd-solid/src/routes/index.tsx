import { createFileRoute } from "@tanstack/solid-router";
import {
  Schema,
  createSchema,
  useSignUpDocuments,
} from "@trieoh/front-core-solid";
import { ModernAuth } from "@trieoh/identityx-sdk-ts-solid";
import { toast } from "@trieoh/ui-solid";
import { useAuthActions } from "@/features/auths/hooks/use-auth-actions";
import { requireGuest } from "@/features/auths/lib/route-guard";

const authSearchSchema = createSchema(
  Schema.Struct({
    redirect: Schema.optional(Schema.String),
  }),
);

export const Route = createFileRoute("/")({
  validateSearch: authSearchSchema,
  beforeLoad: requireGuest,
  component: AuthPage,
});

function AuthPage() {
  const signup = useSignUpDocuments({
    locale: "en",
    projectId: import.meta.env.VITE_TRIEOH_AUTH_PROJECT_ID,
    urls: { terms: "/terms", privacy_policy: "/privacy" },
  });
  const search = Route.useSearch();
  const { handleLoginSuccess } = useAuthActions();

  const onLoginSuccess = () => handleLoginSuccess(search().redirect);

  const onSignUpSuccess = async () => {
    toast.success("Account successfully created!");
  };

  const onFailed = async (message: string, trace?: string[]) => {
    const description = trace?.join("\n").replaceAll("trace: ", "");
    toast.warning(`Auth Failed: ${message}`, { description });
  };

  // ModernAuth switches between sign in and sign up itself (and back to sign
  // in after a sign up), like the React page did with SignIn/SignUp.
  // No OAuth providers: Informd has no OAuth callback route.
  return (
    <main class="flex h-screen items-center justify-center px-4 py-2">
      <ModernAuth
        as="div"
        locale="en"
        initialView="signin"
        providers={[]}
        legalDocumentsState={signup.state()}
        legalDocuments={signup.documents()}
        onLegalDocumentsChanged={signup.refresh}
        compact
        onLoginSuccess={onLoginSuccess}
        onSignUpSuccess={onSignUpSuccess}
        onFailed={onFailed}
      />
    </main>
  );
}
