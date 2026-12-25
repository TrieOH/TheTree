import {
  accountAction,
  blockMessage,
  clearBlock,
  httpBffTransport,
  type IdentityProblem,
} from "@trieoh/front-core/auth/bff/client";
import {
  AuthLayout,
  AuthUIProvider,
  Heading,
  useAuth,
} from "@trieoh/identityx-sdk-ts-solid";
import {
  Button,
  Dialog,
  EmptyState,
  Markdown,
  Skeleton,
  Switch,
} from "@trieoh/ui-solid";
import { createSignal, createUniqueId, Show } from "solid-js";
import { useQuery } from "./tanstack-query";
import { fetchLegalDocument, legalText } from "../lib/legal-documents";
import { useAnalyticsOptOut, setAnalyticsOptOut } from "./posthog";

export function AccountActions(props: {
  locale: "pt" | "en";
  token?: string;
  onSignOut?: () => void;
}) {
  const pt = () => props.locale === "pt";
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal("");
  const optedOut = useAnalyticsOptOut();
  const enabled = () => !optedOut();
  const [confirming, setConfirming] = createSignal(false);
  const id = createUniqueId();
  const closeLabel = () => (pt() ? "Encerrar conta" : "Close account");
  async function run(close: boolean) {
    if (busy()) return;
    setBusy(true);
    setError("");
    try {
      await accountAction(
        (input) => httpBffTransport.call("request", input),
        close,
        props.token,
      );
      if (close) {
        clearBlock();
        (props.onSignOut ?? (() => location.replace("/")))();
      }
    } catch (e) {
      setConfirming(false);
      setError(e instanceof Error ? e.message : "Request failed");
    } finally {
      setBusy(false);
    }
  }
  return (
    <section class="w-full space-y-3 py-4">
      <Show when={!props.token}>
        <div class="relative flex items-center justify-between gap-5 rounded-2xl border border-border bg-card p-4">
          <div class="min-w-0">
            <label
              for={id}
              class="cursor-pointer text-sm font-semibold after:absolute after:inset-0"
            >
              {pt() ? "Análise de uso" : "Usage analytics"}
            </label>
            <p
              id={id + "-description"}
              class="mt-1 text-xs leading-relaxed text-muted-foreground"
            >
              {enabled()
                ? pt()
                  ? "Após o login, usamos o ID da conta para analisar o uso, sem enviar seu e-mail."
                  : "After sign-in, usage analytics uses your account ID without your email."
                : pt()
                  ? "Desativada neste navegador."
                  : "Off in this browser."}
            </p>
          </div>
          <Switch
            id={id}
            aria-describedby={id + "-description"}
            checked={enabled()}
            onChange={(next) => {
              setAnalyticsOptOut(!next);
            }}
          />
        </div>
      </Show>
      <div class="flex flex-wrap items-center gap-2">
        <Button
          variant="outline"
          disabled={busy()}
          onClick={() => void run(false)}
        >
          {pt() ? "Baixar meus dados" : "Download my data"}
        </Button>
        <Button
          variant="ghost"
          class="text-destructive"
          disabled={busy()}
          onClick={() => setConfirming(true)}
        >
          {closeLabel()}
        </Button>
      </div>
      <Show when={error()}>
        <p class="text-sm text-destructive" role="alert">
          {error()}
        </p>
      </Show>
      <Dialog
        open={confirming()}
        role="alertdialog"
        size="sm"
        preventClose={busy()}
        onOpenChange={setConfirming}
        title={pt() ? "Encerrar sua conta?" : "Close your account?"}
        description={
          pt()
            ? "Sua conta será desativada e você sairá de todos os dispositivos. Baixe seus dados antes de continuar se quiser guardar uma cópia."
            : "Your account will be deactivated and you will be signed out everywhere. Download your data first if you want a copy."
        }
        footer={
          <>
            <Button
              variant="outline"
              disabled={busy()}
              onClick={() => setConfirming(false)}
            >
              {pt() ? "Cancelar" : "Cancel"}
            </Button>
            <Button
              variant="destructive"
              disabled={busy()}
              onClick={() => void run(true)}
            >
              {closeLabel()}
            </Button>
          </>
        }
      />
    </section>
  );
}

export function BlockedAccount(props: {
  problem: IdentityProblem;
  locale: "pt" | "en";
  onSignOut?: () => void;
}) {
  const { auth } = useAuth();
  const pt = () => props.locale === "pt";
  return (
    <AuthUIProvider locale={pt() ? "pt-BR" : "en"}>
      <AuthLayout>
        <section class="relative z-10 w-full max-w-md space-y-5 rounded-2xl border border-border bg-card p-6 text-card-foreground shadow-sm sm:p-8">
          <Heading
            compact={false}
            title={blockMessage(props.problem, pt())}
            subtitle={
              props.problem.error_id === "sign-ups-closed"
                ? pt()
                  ? "Se já tem conta, você ainda pode entrar."
                  : "You can still sign in with an existing account."
                : pt()
                  ? "O acesso a esta conta está indisponível."
                  : "Access to this account is unavailable."
            }
          />
          <Show when={props.problem.reason}>
            <p class="rounded-xl bg-muted p-4 text-sm wrap-anywhere">
              {props.problem.reason}
            </p>
          </Show>
          <Show when={props.problem.contact_email}>
            {(email) => (
              <p>
                {pt()
                  ? "Para contestar, baixar dados ou pedir exclusão, escreva para "
                  : "For an appeal, data copy or deletion, contact "}
                <a
                  class="font-medium underline underline-offset-4 wrap-anywhere"
                  href={"mailto:" + email()}
                >
                  {email()}
                </a>
              </p>
            )}
          </Show>
          <Show when={props.problem.data_access_token}>
            {(token) => (
              <AccountActions
                locale={props.locale}
                token={token()}
                onSignOut={props.onSignOut}
              />
            )}
          </Show>
          <Button
            onClick={async () => {
              if (props.problem.error_id !== "sign-ups-closed")
                await auth.logout({ forceLogout: true });
              clearBlock();
              (props.onSignOut ?? (() => location.replace("/auth")))();
            }}
          >
            {pt() ? "Voltar ao login" : "Back to sign in"}
          </Button>
        </section>
      </AuthLayout>
    </AuthUIProvider>
  );
}

export function LegalDocumentState(props: {
  locale: "pt" | "en";
  loading: boolean;
  failed: boolean;
  retry: () => void;
}) {
  const pt = () => props.locale === "pt";
  return (
    <Show
      when={!props.loading}
      fallback={
        <div role="status" class="space-y-4 py-6">
          <span class="sr-only">
            {pt() ? "Carregando documento…" : "Loading document…"}
          </span>
          <Skeleton class="h-10 w-2/3" />
          <Skeleton class="h-5 w-full" />
          <Skeleton class="h-5 w-5/6" />
          <Skeleton class="h-5 w-3/4" />
        </div>
      }
    >
      <EmptyState
        glow={false}
        title={
          props.failed
            ? pt()
              ? "Não foi possível carregar o documento"
              : "Could not load the document"
            : pt()
              ? "Documento ainda não publicado"
              : "Not published yet"
        }
        description={
          props.failed
            ? pt()
              ? "Confira sua conexão e tente novamente."
              : "Check your connection and try again."
            : undefined
        }
        action={
          <Show when={props.failed}>
            <Button variant="outline" onClick={props.retry}>
              {pt() ? "Tentar novamente" : "Try again"}
            </Button>
          </Show>
        }
      />
    </Show>
  );
}

export function LegalPage(props: {
  kind: "terms" | "privacy_policy";
  projectId: string;
}) {
  const query = useQuery(() => ({
    queryKey: ["legal", props.projectId, props.kind],
    queryFn: () => fetchLegalDocument(props.kind, props.projectId),
  }));
  return (
    <main class="mx-auto max-w-3xl p-8">
      <h1 class="text-2xl font-semibold">
        {props.kind === "terms" ? "Terms" : "Privacy policy"}
      </h1>
      <Show
        when={query().data}
        fallback={
          <LegalDocumentState
            locale="en"
            loading={query().isPending}
            failed={query().isError}
            retry={() => void query().refetch()}
          />
        }
      >
        {(doc) => (
          <>
            <p>Version {doc().version}</p>
            <Markdown source={legalText(doc(), "en").content} />
          </>
        )}
      </Show>
    </main>
  );
}

export function EmailAction(props: { reset: boolean }) {
  const { auth } = useAuth();
  const token = new URLSearchParams(location.search).get("token");
  const [message, setMessage] = createSignal(token ? "" : "Missing token");
  const [done, setDone] = createSignal(false);
  const [busy, setBusy] = createSignal(false);
  return (
    <form
      class="mx-auto flex max-w-sm flex-col gap-4 p-8"
      onSubmit={async (e) => {
        e.preventDefault();
        if (!token || busy()) return;
        setBusy(true);
        try {
          const result = props.reset
            ? await auth.resetPassword(
                token,
                String(new FormData(e.currentTarget).get("password")),
              )
            : await auth.verifyEmail(token);
          setDone(result.success);
          setMessage(
            result.success ? "Success. You can sign in now." : result.message,
          );
        } catch {
          setMessage("Request failed. Try again.");
        } finally {
          setBusy(false);
        }
      }}
    >
      <Show when={props.reset}>
        <input
          name="password"
          type="password"
          autocomplete="new-password"
          required
          minlength={8}
          placeholder="New password"
        />
      </Show>
      <Button type="submit" disabled={!token || done() || busy()}>
        {props.reset ? "Reset password" : "Verify email"}
      </Button>
      <p role="status">{message()}</p>
      <a href="/">Sign in</a>
    </form>
  );
}
