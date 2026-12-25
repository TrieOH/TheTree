import {
  accountAction,
  blockMessage,
  clearBlock,
  httpBffTransport,
  type IdentityProblem,
} from "@trieoh/front-core/auth/bff/client";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button, Markdown } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import { useQuery } from "./tanstack-query";
import { fetchLegalDocument, legalText } from "../lib/legal-documents";
import { isAnalyticsOptedOut, setAnalyticsOptOut } from "./posthog";

export function AccountActions(props: {
  locale: "pt" | "en";
  token?: string;
  onSignOut?: () => void;
}) {
  const pt = () => props.locale === "pt";
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal("");
  const [enabled, setEnabled] = createSignal(!isAnalyticsOptedOut());
  async function run(close: boolean) {
    if (
      close &&
      !window.confirm(
        pt()
          ? "Encerrar sua conta e sair de todos os dispositivos?"
          : "Close your account and sign out everywhere?",
      )
    )
      return;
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
      setError(e instanceof Error ? e.message : "Request failed");
    } finally {
      setBusy(false);
    }
  }
  return (
    <section class="flex flex-col items-start gap-4 py-4">
      <Show when={!props.token}>
        <label>
          <input
            type="checkbox"
            checked={enabled()}
            onChange={(e) => {
              setEnabled(e.currentTarget.checked);
              setAnalyticsOptOut(!e.currentTarget.checked);
            }}
          />{" "}
          {pt() ? "Permitir análise de uso" : "Allow usage analytics"}
        </label>
      </Show>
      <Button disabled={busy()} onClick={() => void run(false)}>
        {pt() ? "Baixar meus dados" : "Download my data"}
      </Button>
      <Button
        variant="outline"
        disabled={busy()}
        onClick={() => void run(true)}
      >
        {pt() ? "Encerrar conta" : "Close account"}
      </Button>
      <p role="alert">{error()}</p>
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
    <main class="mx-auto flex max-w-lg flex-col gap-4 p-8">
      <h1 class="text-2xl font-semibold">
        {blockMessage(props.problem, pt())}
      </h1>
      <p>{props.problem.reason}</p>
      <Show when={props.problem.contact_email}>
        {(email) => (
          <p>
            {pt()
              ? "Para contestar, baixar dados ou pedir exclusão, escreva para "
              : "For an appeal, data copy or deletion, contact "}
            <a href={"mailto:" + email()}>{email()}</a>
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
    </main>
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
          <p>
            {query().isPending
              ? "Loading…"
              : query().isError
                ? "Could not load document."
                : "No published document."}
          </p>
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
