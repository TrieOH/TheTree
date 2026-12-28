import { requireGuest } from "@/features/auth/model/route-guard";
import { createFileRoute } from "@tanstack/solid-router";
import { useSignUpDocuments } from "@trieoh/front-core-solid";
import { ModernAuth } from "@trieoh/identityx-sdk-ts-solid";
import { toast } from "@trieoh/ui-solid";
import { projectId } from "@/features/auth/api/session";
import { legalUrls } from "@/shared/lib/legal-urls";

export const Route = createFileRoute("/auth/")({
  beforeLoad: requireGuest,
  component: Login,
});

function Login() {
  const navigate = Route.useNavigate();
  const documents = useSignUpDocuments({
    locale: "pt",
    projectId,
    urls: legalUrls,
  });
  return (
    <ModernAuth
      compact
      as="div"
      locale="pt-BR"
      labels={{
        signin: {
          title: "Entrar no Payssage",
          subtitle: "Use seu e-mail para acessar o painel.",
        },
        signup: {
          title: "Criar conta",
          subtitle: "Cadastre-se para integrar pagamentos.",
        },
      }}
      icon={false}
      background={false}
      legalDocumentsState={documents.state()}
      legalDocuments={documents.documents()}
      onLegalDocumentsChanged={documents.refresh}
      onLoginSuccess={async () => {
        await navigate({ to: "/admin", replace: true });
      }}
      onSignUpSuccess={async () => {
        toast.success("Conta criada com sucesso.");
      }}
      onFailed={async (message) => {
        toast.error(message);
      }}
    />
  );
}
