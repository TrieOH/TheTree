import { createFileRoute, Link, notFound } from "@tanstack/solid-router";
import { Callout, PageHeader, toast } from "@trieoh/ui-solid";
import { Match, Switch, createSignal, onSettled, Show } from "solid-js";
import {
  AuthLayout,
  ModernResendVerification,
  ModernForgotPassword,
  ModernResetPassword,
  ModernSetup,
  ModernVerifyEmail,
  useAuth,
} from "@trieoh/identityx-sdk-ts-solid";
import { AuthBackground } from "@/features/auth/Background";

const actions = [
  "setup",
  "forgot-password",
  "reset-password",
  "reset",
  "verify-email",
  "verify",
  "resend-verification",
];

export const Route = createFileRoute("/auth/$action")({
  beforeLoad: ({ params }) => {
    if (!actions.includes(params.action)) throw notFound();
  },
  validateSearch: (search: Record<string, unknown>) => ({
    token: typeof search.token === "string" ? search.token : "",
  }),
  component: ActionPage,
});

function failed(message: string) {
  toast.error(message);
  return Promise.resolve();
}

function Setup() {
  const { auth } = useAuth();
  const navigate = Route.useNavigate();
  const [pending, setPending] = createSignal(false);
  onSettled(() => {
    void auth
      .isSetupDone()
      .then((result) => {
        // GET /auth/setup returns 204 only while setup is open.
        if (result.success) setPending(true);
        else void navigate({ to: "/auth", replace: true });
      })
      .catch(() => {
        toast.error("Não foi possível consultar a configuração.");
        void navigate({ to: "/auth", replace: true });
      });
  });
  return (
    <Show
      when={pending()}
      fallback={<p role="status">Verificando configuração…</p>}
    >
      <ModernSetup
        onFailed={failed}
        onSuccess={() => navigate({ to: "/", replace: true })}
      />
    </Show>
  );
}

function ActionPage() {
  const params = Route.useParams();
  const search = Route.useSearch();
  const action = () => params().action;
  return (
    <AuthLayout background={search().compact ? false : <AuthBackground />}>
      <div class="w-full max-w-md space-y-6">
        <Switch>
          <Match when={action() === "setup"}>
            <Setup />
          </Match>
          <Match when={action() === "forgot-password"}>
            <PageHeader title="Recuperar senha" />
            <ModernForgotPassword onFailed={failed} />
          </Match>
          <Match when={action() === "resend-verification"}>
            <PageHeader title="Reenviar verificação" />
            <ModernResendVerification onFailed={failed} />
          </Match>
          <Match when={!search().token}>
            <Callout tone="destructive">Link inválido ou incompleto.</Callout>
          </Match>
          <Match when={action() === "reset-password" || action() === "reset"}>
            <PageHeader title="Redefinir senha" />
            <ModernResetPassword token={search().token} onFailed={failed} />
          </Match>
          <Match when={action() === "verify-email" || action() === "verify"}>
            <ModernVerifyEmail token={search().token} />
          </Match>
        </Switch>
        <Link
          to="/auth"
          class="block text-center text-sm text-accent hover:underline"
        >
          Voltar ao login
        </Link>
      </div>
    </AuthLayout>
  );
}
