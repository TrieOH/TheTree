import Headset from "~icons/lucide/headset";
import Mail from "~icons/lucide/mail";
import { createFileRoute } from "@tanstack/solid-router";
import { Button, Field, Input, Textarea } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";

const SUPPORT_EMAIL = "suporte@trieoh.com";

export const Route = createFileRoute("/contact")({
  staticData: { publicFooter: true },
  head: () => ({ meta: [{ title: "Contato | Univents" }] }),
  component: ContactPage,
});

function ContactPage() {
  const [subject, setSubject] = createSignal("");
  const [message, setMessage] = createSignal("");
  const [copyStatus, setCopyStatus] = createSignal("");

  const copyAddress = async () => {
    try {
      await navigator.clipboard.writeText(SUPPORT_EMAIL);
      setCopyStatus("Endereço copiado.");
    } catch {
      setCopyStatus("Selecione e copie o endereço acima.");
    }
  };

  return (
    <section class="mx-auto max-w-5xl px-4 py-7 sm:px-6 md:py-9">
      <header class="border-b border-border pb-5">
        <div class="flex items-center gap-3">
          <div
            aria-hidden="true"
            class="flex size-9 shrink-0 items-center justify-center rounded-xl border border-primary/10 bg-primary/5 text-primary"
          >
            <Headset class="size-5" />
          </div>
          <h1 class="text-3xl font-semibold tracking-tight">Contato</h1>
        </div>
        <p class="mt-2 max-w-prose text-muted-foreground">
          Fale com a equipe do Univents sobre sua conta, compras ou uso da
          plataforma.
        </p>
      </header>
      <div class="mt-6 grid items-start gap-6 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
        <section class="rounded-xl border border-border bg-muted/30 p-5 sm:p-6">
          <h2 class="flex items-center gap-2 font-semibold">
            <Mail class="size-4 text-primary" aria-hidden="true" />
            E-mail de suporte
          </h2>
          <a
            href={`mailto:${SUPPORT_EMAIL}`}
            class="mt-2 block w-fit break-all underline underline-offset-4"
          >
            {SUPPORT_EMAIL}
          </a>
          <Button variant="outline" class="mt-4" onClick={copyAddress}>
            Copiar endereço
          </Button>
          <p role="status" class="mt-2 text-sm text-muted-foreground">
            {copyStatus()}
          </p>
        </section>
        <form
          class="space-y-4 rounded-xl border border-border bg-card p-5 shadow-sm sm:p-6"
          onSubmit={(event) => {
            event.preventDefault();
            if (!subject().trim() || !message().trim()) return;
            window.location.href = `mailto:${SUPPORT_EMAIL}?subject=${encodeURIComponent(subject().trim())}&body=${encodeURIComponent(message().trim())}`;
          }}
        >
          <div>
            <h2 class="text-lg font-semibold">Preparar mensagem</h2>
            <p class="mt-1 text-sm text-muted-foreground">
              O botão abre seu aplicativo de e-mail com a mensagem preenchida.
              Revise e envie por lá.
            </p>
          </div>
          <Field label="Assunto" required>
            {({ id }) => (
              <Input
                id={id}
                required
                value={subject()}
                onInput={(event) => setSubject(event.currentTarget.value)}
              />
            )}
          </Field>
          <Field label="Mensagem" required>
            {({ id }) => (
              <Textarea
                id={id}
                required
                rows={5}
                value={message()}
                onInput={(event) => setMessage(event.currentTarget.value)}
              />
            )}
          </Field>
          <Button
            type="submit"
            class="min-h-11 w-full sm:w-auto"
            disabled={!subject().trim() || !message().trim()}
          >
            Abrir aplicativo de e-mail
          </Button>
        </form>
      </div>
    </section>
  );
}
