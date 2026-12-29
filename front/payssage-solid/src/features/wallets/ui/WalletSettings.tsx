import { Link, useNavigate } from "@tanstack/solid-router";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { Button, Callout, InputLabel, Switch, toast } from "@trieoh/ui-solid";
import { createSignal, createUniqueId, Show } from "solid-js";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { DeleteRow } from "@/features/deletion/ui/DeleteRow";
import { WalletTransfer } from "@/features/transfers/ui/WalletTransfer";
import { problemId } from "@/shared/lib/api-response";
import { filled } from "@/shared/lib/forms";
import { ruleTexts } from "@/errors";
import { useSettingsForm } from "../api";
import { feeText, readFee } from "../model/settings";
import { SandboxSwitch } from "./SandboxSwitch";

const wholeNumbers = [
  "default_deadline_minutes",
  "card_attempt_limit",
] as const;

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
  const [needsApp, setNeedsApp] = createSignal(false);
  /** The fee as it is typed, since what is saved isn't in percent. */
  const [fee, setFee] = createSignal<string>();
  const form = useSettingsForm(() => props.wallet, {
    saved: () => {
      setFee(undefined);
      toast.success("Configurações salvas.");
    },
    failed: (error) => setNeedsApp(problemId(error) === "fee-needs-collector"),
  });
  const locked = () => !may("admin") || form.saving();
  const ready = () =>
    form.changed() &&
    filled(form.value("name"), ...wholeNumbers.map(form.value));
  /** A field that says what is wrong while the person types. */
  const live = (name: "name" | (typeof wholeNumbers)[number]) => {
    const field = form.field(name);
    return {
      name,
      get value() {
        return field.value;
      },
      get error() {
        return filled(field.value) ? field.error : ruleTexts.required;
      },
      onInput: (event: { currentTarget: unknown }) => {
        field.onInput(event);
        form.check(name);
      },
    };
  };
  const name = live("name");
  const deadline = live("default_deadline_minutes");
  const attempts = live("card_attempt_limit");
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
          setNeedsApp(false);
          void form.submit(event);
        }}
      >
        <div class="grid lg:grid-cols-2">
          <div class="grid content-start gap-4 p-4 sm:grid-cols-2 sm:p-5">
            <InputLabel
              {...accessInput}
              label="Nome da carteira"
              class="sm:col-span-2"
              maxlength={100}
              disabled={locked()}
              {...name}
            />
            <InputLabel
              {...accessInput}
              label="Sua taxa (%)"
              inputmode="decimal"
              value={fee() ?? feeText(props.wallet.fee_bps)}
              disabled={locked()}
              error={
                form.error("fee_bps") && "Use um número de 0 a 100, como 2,5."
              }
              hint="A parte da carteira em cada novo pagamento. Doações não têm taxa."
              onInput={(event) => {
                setFee(event.currentTarget.value);
                form.set("fee_bps", readFee(event.currentTarget.value));
                form.check("fee_bps");
              }}
            />
            <InputLabel
              {...accessInput}
              label="Prazo para pagar (minutos)"
              inputmode="numeric"
              disabled={locked()}
              hint="Vale para pagamentos que chegam sem prazo. Com 0, não há prazo."
              {...deadline}
            />
            <InputLabel
              {...accessInput}
              label="Cartões recusados por dia"
              class="sm:col-span-2"
              inputmode="numeric"
              disabled={locked()}
              hint="Depois desse número, o pedido ou o comprador não tenta outro cartão."
              {...attempts}
            />
          </div>
          <div class="divide-y divide-border border-border px-4 max-lg:border-t sm:px-5 lg:border-l lg:py-2">
            <Toggle
              title="Devoluções por apps"
              description="Desligar bloqueia todas as chaves de uma vez. Pessoas da equipe continuam podendo devolver."
              checked={Boolean(form.value("refunds_allowed"))}
              disabled={locked()}
              onChange={(allowed) => form.set("refunds_allowed", allowed)}
            />
            <Toggle
              title="Doações"
              description="Aceita dinheiro sem um pedido por trás."
              checked={Boolean(form.value("donations_allowed"))}
              disabled={locked()}
              onChange={(allowed) => form.set("donations_allowed", allowed)}
            />
            <div class="py-4">
              <AccessSelect
                caption="Quem recebe os avisos"
                searchable={false}
                disabled={locked()}
                value={form.value("notify")}
                options={[
                  { value: "owner", label: "Só o proprietário" },
                  ...(search().org || form.value("notify") === "admins"
                    ? [
                        {
                          value: "admins",
                          label: "Proprietário e administradores",
                        },
                      ]
                    : []),
                ]}
                onChange={(notify) =>
                  form.set("notify", notify === "admins" ? "admins" : "owner")
                }
              />
            </div>
          </div>
        </div>
        <Show when={form.failure()}>
          <Callout tone="destructive" class="mx-4 mb-4 sm:mx-5" shape="soft">
            <span role="alert">{form.failure()}</span>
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
              {form.changed() ? "Há alterações não salvas." : ""}
            </p>
            <Show when={form.changed()}>
              <Button
                variant="ghost"
                disabled={locked()}
                onClick={() => {
                  setFee(undefined);
                  form.reset();
                }}
              >
                Descartar
              </Button>
            </Show>
            <Button type="submit" disabled={locked() || !ready()}>
              {form.saving() ? "Salvando…" : "Salvar alterações"}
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
