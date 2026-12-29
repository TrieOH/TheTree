import { Link, useNavigate } from "@tanstack/solid-router";
import { Button, Callout, InputLabel, Skeleton } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import UserX from "~icons/lucide/user-x";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { QueryState } from "@/features/admin/shell/QueryState";
import { SettingRow } from "@/features/admin/shell/SettingRow";
import { listText } from "@/features/deletion/model/deletion";
import { dateText } from "@/shared/lib/dates";
import { act, ask } from "@/shared/lib/act";
import { useCloseAccount, useClosingPreview } from "../api/closing";

const problems = {
  "account-in-use":
    "Algo começou agora e precisa terminar antes. Veja o que falta e tente de novo.",
  "account-not-closed":
    "A conta não foi encerrada e tudo continua como estava. Tente de novo.",
  "identity-unavailable":
    "O serviço de contas não respondeu. Nada mudou. Tente de novo em alguns minutos.",
};

function CloseDialog(props: { email: string; close: () => void }) {
  const navigate = useNavigate();
  const preview = useClosingPreview();
  const closing = useCloseAccount();
  const pending = () => closing.result().isPending;
  const [typed, setTyped] = createSignal("");
  const [error, setError] = createSignal("");
  const organizations = () => preview().data?.organizations ?? [];
  const busy = () => preview().data?.wallets_in_progress ?? [];
  const wallets = () => preview().data?.wallets ?? [];
  const blocked = () => Boolean(organizations().length || busy().length);
  const ready = () =>
    preview().isSuccess &&
    !blocked() &&
    typed().trim().toLowerCase() === props.email.toLowerCase();
  async function submit() {
    if (!ready()) return;
    setError("");
    await act(
      ask(
        () => closing.mutateAsync(),
        "Não foi possível encerrar a conta. Tente de novo.",
        problems,
      ),
      {
        done: "Conta encerrada. Para voltar, entre de novo em até 30 dias.",
        after: () => void navigate({ to: "/auth", replace: true }),
        onProblem: (text) => {
          setError(text);
          void preview().refetch();
        },
      },
    );
  }
  return (
    <FormDialog
      danger
      title="Encerrar conta"
      description={props.email}
      icon={<UserX />}
      submitLabel="Encerrar conta"
      pendingLabel="Encerrando…"
      pending={pending()}
      disabled={!ready()}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <QueryState
        query={preview()}
        noun="o que muda"
        skeleton={<Skeleton class="h-28 w-full rounded-lg" />}
      >
        <Show
          when={!blocked()}
          fallback={
            <Callout tone="warning" title="Antes de encerrar">
              <ul class="grid gap-2.5">
                <Show when={organizations().length}>
                  <li>
                    Transfira ou exclua{" "}
                    <strong class="font-medium">
                      {listText(organizations())}
                    </strong>
                    , que {organizations().length === 1 ? "é sua" : "são suas"}.{" "}
                    <Link
                      to="/admin/organizations"
                      search={{}}
                      class="font-medium underline underline-offset-4"
                    >
                      Abrir organizações
                    </Link>
                  </li>
                </Show>
                <Show when={busy().length}>
                  <li>
                    Espere os pagamentos e as devoluções em andamento de{" "}
                    <strong class="font-medium">{listText(busy())}</strong>.
                  </li>
                </Show>
              </ul>
            </Callout>
          }
        >
          <ul class="list-disc space-y-1.5 pl-5 text-muted-foreground">
            <li>
              Você sai de todos os aparelhos e deixa de acessar as equipes de
              que participa.
            </li>
            <Show when={wallets().length}>
              <li>
                {wallets().length === 1 ? "A carteira " : "As carteiras "}
                <strong class="font-medium text-foreground">
                  {listText(wallets())}
                </strong>{" "}
                {wallets().length === 1 ? "para" : "param"} de receber na hora.
              </li>
            </Show>
            <li>
              Se entrar de novo até{" "}
              <strong class="font-medium text-foreground">
                {dateText(preview().data?.erased_at ?? "")}
              </strong>
              , tudo volta. Depois disso é apagado para sempre.
            </li>
          </ul>
          <InputLabel
            {...accessInput}
            label="Seu e-mail"
            type="email"
            autocomplete="off"
            hint={`Digite ${props.email} para confirmar.`}
            value={typed()}
            disabled={pending()}
            error={error() || undefined}
            onInput={(event) => {
              setTyped(event.currentTarget.value);
              setError("");
            }}
          />
        </Show>
      </QueryState>
    </FormDialog>
  );
}

export function CloseAccount(props: { email: string }) {
  const [open, setOpen] = createSignal(false);
  return (
    <>
      <SettingRow
        icon={<UserX />}
        title="Encerrar conta"
        description="Suas carteiras pessoais vão junto. Você tem 30 dias para voltar atrás."
      >
        <Button
          variant="outline"
          class="border-destructive/40 text-destructive hover:bg-destructive/10 hover:text-destructive dark:text-destructive-foreground dark:hover:text-destructive-foreground"
          onClick={() => setOpen(true)}
        >
          Encerrar…
        </Button>
      </SettingRow>
      <Show when={open()}>
        <CloseDialog email={props.email} close={() => setOpen(false)} />
      </Show>
    </>
  );
}
