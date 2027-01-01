import { Button, Dialog, InputLabel } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import Mail from "~icons/lucide/mail";
import MailCheck from "~icons/lucide/mail-check";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { act, ask } from "@/shared/lib/act";
import { useChangeEmail } from "../api/security";
import { sameEmail } from "../model/security";

const already = "Este já é o e-mail da sua conta.";

/** Asks for the new address, then says what to do with the two messages. */
export function EmailDialog(props: { email: string; close: () => void }) {
  const change = useChangeEmail();
  const [email, setEmail] = createSignal("");
  const [error, setError] = createSignal("");
  const [sent, setSent] = createSignal(false);
  const pending = () => change.result().isPending;
  async function submit() {
    if (sameEmail(email(), props.email)) return setError(already);
    setError("");
    await act(
      ask(
        () => change.mutateAsync(email()),
        "Não foi possível enviar. Confira o endereço e tente de novo.",
        { "same-email": already },
      ),
      { after: () => setSent(true), onProblem: setError },
    );
  }
  return (
    <Show
      when={!sent()}
      fallback={
        <Dialog
          open
          class="sm:max-w-115"
          title="Abra os dois e-mails"
          description="A troca só vale depois que os dois endereços forem confirmados."
          onOpenChange={() => props.close()}
          footer={<Button onClick={() => props.close()}>Entendi</Button>}
        >
          <div class="grid gap-4 text-sm">
            <ul class="divide-y divide-border rounded-lg border border-border">
              <For
                each={[
                  { label: "Endereço atual", address: props.email },
                  { label: "Endereço novo", address: email().trim() },
                ]}
              >
                {({ label, address }) => (
                  <li class="flex items-center gap-3 px-3.5 py-2.5">
                    <MailCheck
                      class="size-4 shrink-0 text-ink"
                      aria-hidden="true"
                    />
                    <div class="min-w-0">
                      <p class="text-xs text-muted-foreground">{label}</p>
                      <p class="truncate font-medium" title={address}>
                        {address}
                      </p>
                    </div>
                  </li>
                )}
              </For>
            </ul>
            <p class="text-muted-foreground">
              Os links valem por 24 horas. Até lá, continue entrando com o
              endereço atual. Depois da troca, você entra de novo com o novo.
            </p>
          </div>
        </Dialog>
      }
    >
      <FormDialog
        title="Alterar e-mail"
        description={`Hoje você entra com ${props.email}`}
        icon={<Mail />}
        submitLabel="Enviar confirmações"
        pendingLabel="Enviando…"
        pending={pending()}
        disabled={!email().trim()}
        close={props.close}
        onSubmit={(form) => {
          if (form.reportValidity()) void submit();
        }}
      >
        <InputLabel
          {...accessInput}
          label="Novo e-mail"
          type="email"
          autocomplete="email"
          required
          maxlength={254}
          placeholder="nome@exemplo.com"
          hint="Enviamos um link para o endereço atual e outro para o novo."
          value={email()}
          disabled={pending()}
          error={error() || undefined}
          onInput={(event) => {
            setEmail(event.currentTarget.value);
            setError("");
          }}
        />
      </FormDialog>
    </Show>
  );
}
