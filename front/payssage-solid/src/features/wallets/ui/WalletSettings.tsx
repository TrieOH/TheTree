import { Link, useNavigate } from "@tanstack/solid-router";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { Button, Callout, InputLabel, Switch } from "@trieoh/ui-solid";
import { createSignal, createUniqueId, Show } from "solid-js";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { DeleteRow } from "@/features/deletion/ui/DeleteRow";
import { WalletTransfer } from "@/features/transfers/ui/WalletTransfer";
import { problemId } from "@/shared/lib/api-response";
import { act, ask } from "@/shared/lib/act";
import { useSaveSettings } from "../api";
import {
  readSettings,
  settingsForm,
  type SettingsForm,
} from "../model/settings";
import { SandboxSwitch } from "./SandboxSwitch";

const problems = {
  "fee-needs-collector":
    "Para cobrar uma taxa, a carteira precisa de um app próprio no provedor. Deixe a taxa em 0 ou cadastre o seu antes.",
  "personal-wallet-taken": "Você já tem uma carteira com esse nome.",
  "org-wallet-name-taken": "A organização já tem uma carteira com esse nome.",
};

function Toggle(props: {
  title: string;
  description: string;
  checked: boolean;
  disabled: boolean;
  onChange: (checked: boolean) => void;
}) {
  const id = createUniqueId();
  return (
    <div class="flex items-center justify-between gap-4 py-3.5 text-sm">
      <label for={id} class="min-w-0">
        <span class="font-medium">{props.title}</span>
        <span class="mt-0.5 block text-[13px] text-muted-foreground">
          {props.description}
        </span>
      </label>
      <Switch
        id={id}
        checked={props.checked}
        disabled={props.disabled}
        onChange={props.onChange}
      />
    </div>
  );
}

export function WalletSettings(props: { wallet: Wallet }) {
  const { may, search } = useConsoleWorkspace();
  const navigate = useNavigate();
  const save = useSaveSettings(props.wallet.id);
  const [form, setForm] = createSignal(settingsForm(props.wallet));
  const [error, setError] = createSignal("");
  const [needsApp, setNeedsApp] = createSignal(false);
  const locked = () => !may("admin") || save.result().isPending;
  const change = (part: Partial<SettingsForm>) => {
    setForm((all) => ({ ...all, ...part }));
    setError("");
  };
  const read = () => readSettings(props.wallet, form());
  async function submit() {
    const { changes } = read();
    if (!changes) return;
    setError("");
    setNeedsApp(false);
    await act(
      ask(
        () => save.mutateAsync(changes),
        "Não foi possível salvar. Tente de novo.",
        problems,
      ),
      {
        done: "Configurações salvas.",
        onProblem: (text, cause) => {
          setNeedsApp(problemId(cause) === "fee-needs-collector");
          setError(text);
        },
      },
    );
  }
  return (
    <div class="grid gap-4">
      <Show when={!may("admin")}>
        <Callout>
          Só quem administra a carteira pode mudar o que está aqui.
        </Callout>
      </Show>
      <form
        novalidate
        class="rounded-xl border border-border bg-card"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <div class="grid lg:grid-cols-2">
          <div class="grid content-start gap-4 p-4 sm:grid-cols-2 sm:p-5">
            <InputLabel
              {...accessInput}
              label="Nome da carteira"
              class="sm:col-span-2"
              maxlength={100}
              value={form().name}
              disabled={locked()}
              error={read().errors.name}
              onInput={(event) => change({ name: event.currentTarget.value })}
            />
            <InputLabel
              {...accessInput}
              label="Sua taxa (%)"
              inputmode="decimal"
              value={form().fee}
              disabled={locked()}
              error={read().errors.fee}
              hint="A parte da carteira em cada novo pagamento. Doações não têm taxa."
              onInput={(event) => change({ fee: event.currentTarget.value })}
            />
            <InputLabel
              {...accessInput}
              label="Prazo para pagar (minutos)"
              inputmode="numeric"
              value={form().deadline}
              disabled={locked()}
              error={read().errors.deadline}
              hint="Vale para pagamentos que chegam sem prazo. Com 0, não há prazo."
              onInput={(event) =>
                change({ deadline: event.currentTarget.value })
              }
            />
            <InputLabel
              {...accessInput}
              label="Cartões recusados por dia"
              class="sm:col-span-2"
              inputmode="numeric"
              value={form().attempts}
              disabled={locked()}
              error={read().errors.attempts}
              hint="Depois desse número, o pedido ou o comprador não tenta outro cartão."
              onInput={(event) =>
                change({ attempts: event.currentTarget.value })
              }
            />
          </div>
          <div class="divide-y divide-border border-border px-4 max-lg:border-t sm:px-5 lg:border-l lg:py-2">
            <Toggle
              title="Devoluções por apps"
              description="Desligar bloqueia todas as chaves de uma vez. Pessoas da equipe continuam podendo devolver."
              checked={form().refunds}
              disabled={locked()}
              onChange={(refunds) => change({ refunds })}
            />
            <Toggle
              title="Doações"
              description="Aceita dinheiro sem um pedido por trás."
              checked={form().donations}
              disabled={locked()}
              onChange={(donations) => change({ donations })}
            />
            <div class="py-4">
              <AccessSelect
                caption="Quem recebe os avisos"
                searchable={false}
                disabled={locked()}
                value={form().notify}
                options={[
                  { value: "owner", label: "Só o proprietário" },
                  ...(search().org || form().notify === "admins"
                    ? [
                        {
                          value: "admins",
                          label: "Proprietário e administradores",
                        },
                      ]
                    : []),
                ]}
                onChange={(notify) =>
                  change({ notify: notify === "admins" ? "admins" : "owner" })
                }
              />
            </div>
          </div>
        </div>
        <Show when={error()}>
          <Callout tone="destructive" class="mx-4 mb-4 sm:mx-5" shape="soft">
            <span role="alert">{error()}</span>
            <Show when={needsApp()}>
              {" "}
              <Link
                to="/admin/collectors"
                search={search()}
                class="font-medium underline underline-offset-4"
              >
                Cadastrar app
              </Link>
            </Show>
          </Callout>
        </Show>
        <Show when={may("admin")}>
          <div class="flex items-center justify-end gap-2 border-t border-border px-4 py-3 sm:px-5">
            <p class="mr-auto text-[13px] text-muted-foreground" role="status">
              {read().changed ? "Há alterações não salvas." : ""}
            </p>
            <Show when={read().changed}>
              <Button
                variant="ghost"
                disabled={locked()}
                onClick={() => change(settingsForm(props.wallet))}
              >
                Descartar
              </Button>
            </Show>
            <Button type="submit" disabled={locked() || !read().changes}>
              {save.result().isPending ? "Salvando…" : "Salvar alterações"}
            </Button>
          </div>
        </Show>
      </form>
      <Show when={may("admin")}>
        <SandboxSwitch wallet={props.wallet} />
      </Show>
      <Show when={may("owner")}>
        <WalletTransfer wallet={props.wallet} />
        <DeleteRow
          kind="wallet"
          item={props.wallet}
          onDeleted={() =>
            void navigate({
              to: "/admin/wallets",
              search: { org: search().org },
            })
          }
        />
      </Show>
    </div>
  );
}
