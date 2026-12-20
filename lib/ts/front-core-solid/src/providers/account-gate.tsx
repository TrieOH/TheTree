import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { createSignal, Show, onCleanup, type ParentProps } from "solid-js";

export function AccountGate(props: ParentProps<{ locale: "pt" | "en" }>) {
  const { auth, isAuthenticated } = useAuth();
  const [required, setRequired] = createSignal(false);
  const requirePassword = () => setRequired(true);
  window.addEventListener("identityx:password-required", requirePassword);
  onCleanup(() =>
    window.removeEventListener("identityx:password-required", requirePassword),
  );
  return (
    <Show
      when={
        !required() &&
        !(isAuthenticated() && auth.profile()?.has_password === false)
      }
      fallback={<AccountForm locale={props.locale} />}
    >
      {props.children}
    </Show>
  );
}

export function AccountForm(props: {
  locale: "pt" | "en";
  confirmEmail?: boolean;
}) {
  const { auth } = useAuth();
  const t = (en: string, pt: string) => (props.locale === "pt" ? pt : en);
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal("");
  const [done, setDone] = createSignal(false);
  const token = new URLSearchParams(window.location.search).get("token");
  const title = () =>
    props.confirmEmail
      ? t("Confirm email change", "Confirmar alteração de e-mail")
      : t("Set your password", "Crie sua senha");
  async function submit(form: HTMLFormElement) {
    if (busy()) return;
    const fields = new FormData(form);
    const password = String(fields.get("password") ?? "");
    if (!props.confirmEmail && password !== fields.get("repeat")) {
      setError(t("Passwords do not match.", "As senhas não coincidem."));
      return;
    }
    setBusy(true);
    setError("");
    try {
      const result = props.confirmEmail
        ? await auth.confirmEmailChange(token!)
        : await auth.setPassword(password);
      if (!result.success) {
        setError(result.message);
        return;
      }
      if (props.confirmEmail) setDone(true);
      else window.location.reload();
    } catch {
      setError(t("Please try again.", "Tente novamente."));
    } finally {
      setBusy(false);
    }
  }
  return (
    <main class="grid min-h-svh place-items-center bg-background p-5 text-foreground">
      <form
        class="w-full max-w-sm space-y-5 rounded-2xl border border-border bg-card p-6 shadow-sm"
        onSubmit={(e) => {
          e.preventDefault();
          void submit(e.currentTarget);
        }}
      >
        <h1 class="text-2xl font-semibold">{title()}</h1>
        <Show
          when={props.confirmEmail}
          fallback={
            <>
              <p class="text-sm">
                {t(
                  "To continue, choose a password with 8 to 72 characters.",
                  "Para continuar, escolha uma senha de 8 a 72 caracteres.",
                )}
              </p>
              <label class="block">
                {t("New password", "Nova senha")}
                <input
                  class="mt-1 block w-full rounded-lg border border-border bg-background p-3"
                  name="password"
                  type="password"
                  autocomplete="new-password"
                  required
                  minlength={8}
                  maxlength={72}
                />
              </label>
              <label class="block">
                {t("Repeat password", "Repita a senha")}
                <input
                  class="mt-1 block w-full rounded-lg border border-border bg-background p-3"
                  name="repeat"
                  type="password"
                  autocomplete="new-password"
                  required
                />
              </label>
            </>
          }
        >
          <p>
            {t(
              "Confirm both the old and new addresses to complete the change. You’ll then need to sign in again.",
              "Confirme os dois endereços, antigo e novo, para concluir a alteração. Depois, entre novamente.",
            )}
          </p>
          <Show when={!token}>
            <p role="alert">{t("Invalid link.", "Link inválido.")}</p>
          </Show>
        </Show>
        <Show when={error()}>
          <p role="alert">{error()}</p>
        </Show>
        <Show
          when={!done()}
          fallback={
            <p role="status">
              {t("Address confirmed.", "Endereço confirmado.")}
            </p>
          }
        >
          <button
            class="w-full rounded-lg bg-foreground p-3 font-semibold text-background disabled:opacity-50"
            type="submit"
            disabled={busy() || (props.confirmEmail && !token)}
          >
            {busy() ? "…" : title()}
          </button>
        </Show>
        <Show
          when={props.confirmEmail}
          fallback={
            <button
              type="button"
              disabled={busy()}
              onClick={async () => {
                await auth.logout({ forceLogout: true });
                window.location.replace("/auth");
              }}
            >
              {t("Sign out", "Sair")}
            </button>
          }
        >
          <a href="/auth" class="block underline">
            {t("Sign in", "Entrar")}
          </a>
        </Show>
      </form>
    </main>
  );
}
