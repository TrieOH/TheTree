import { Show, createSignal, onCleanup } from "solid-js";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button, Input } from "@trieoh/ui-solid";
import MailCheck from "~icons/lucide/mail-check";
import ArrowRight from "~icons/lucide/arrow-right";
import { toast } from "@/shared/ui/toast";
import { classifyError } from "@/shared/lib/service-error";

export function ResendVerificationForm() {
  const { auth } = useAuth();
  const [sending, setSending] = createSignal(false);
  const [submittedEmail, setSubmittedEmail] = createSignal("");
  const [error, setError] = createSignal("");
  let pending = false;
  let active = true;
  onCleanup(() => { active = false; });

  function showError(message: string) {
    if (!active) return;
    setError(message);
    toast.error(message);
  }

  async function submit(event: SubmitEvent & { currentTarget: HTMLFormElement }) {
    event.preventDefault();
    if (pending) return;
    const email = String(new FormData(event.currentTarget).get("email") ?? "").trim();
    if (!email) return;

    pending = true;
    setSending(true);
    setError("");
    try {
      const result = await auth.resendVerifyEmail(email);
      if (!active) return;
      if (result.success) {
        setSubmittedEmail(email);
        toast.success("Solicitação recebida.");
      } else {
        const failure = classifyError(result);
        showError(failure.transient ? failure.message : "Não foi possível solicitar um novo link.");
      }
    } catch (cause) {
      showError(classifyError(cause).message);
    } finally {
      pending = false;
      if (active) setSending(false);
    }
  }

  return (
    <Show
      when={submittedEmail()}
      fallback={
        <form onSubmit={submit} class="space-y-5">
          <header class="space-y-2">
            <h1 class="text-xl font-semibold tracking-tight sm:text-2xl">Novo link de verificação</h1>
            <p class="text-sm leading-relaxed text-muted-foreground">
              Informe o endereço usado no cadastro para solicitar outro link.
            </p>
          </header>
          <div class="space-y-1.5">
            <label for="verification-email" class="block text-sm font-medium">E-mail da conta</label>
            <Input
              id="verification-email"
              name="email"
              type="email"
              autocomplete="email"
              value={auth.profile()?.email ?? ""}
              class="h-10"
              required
            />
          </div>
          <Button type="submit" class="h-10 w-full justify-between" disabled={sending()}>
            {sending() ? "Solicitando…" : "Solicitar novo link"}
            <ArrowRight class="size-4" aria-hidden="true" />
          </Button>
          {error() && <p role="alert" class="text-sm text-destructive">{error()}</p>}
        </form>
      }
    >
      <section class="space-y-5">
        <div role="status" class="space-y-2">
          <h1 class="flex items-center gap-2.5 text-xl font-semibold tracking-tight sm:text-2xl">
            <MailCheck class="size-5 shrink-0 text-emerald-600 dark:text-emerald-400" aria-hidden="true" />
            Confira sua caixa de entrada
          </h1>
          <p class="text-sm leading-relaxed text-muted-foreground">
            A solicitação para <strong class="wrap-anywhere font-medium text-foreground">{submittedEmail()}</strong> foi recebida.
            Abra o link de verificação quando ele chegar. Confira também a pasta de spam.
          </p>
        </div>
        <Button type="button" variant="outline" onClick={() => setSubmittedEmail("")}>
          Solicitar para outro e-mail
        </Button>
      </section>
    </Show>
  );
}
