import type { Intent, Wallet } from "@trieoh/payssage-api/schemas";
import {
  Button,
  Callout,
  InputLabel,
  Skeleton,
  TextareaLabel,
} from "@trieoh/ui-solid";
import { Link } from "@tanstack/solid-router";
import { createSignal, For, Show } from "solid-js";
import TestTube from "~icons/lucide/test-tube-diagonal";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { QueryState } from "@/features/admin/shell/QueryState";
import { useSellers } from "@/features/sellers/api";
import {
  money,
  readMoney,
  statuses,
} from "@/features/transactions/model/transactions";
import { PaymentStatus } from "@/features/transactions/ui/TransactionTable";
import { providerName } from "@/shared/lib/providers";
import { SectionHeader } from "@/shared/ui/SectionHeader";
import { act, ask } from "@/shared/lib/act";
import { shortId } from "@/shared/lib/text";
import { keyIn } from "@/shared/lib/keys-of";
import { useSimulatePayment } from "../api";
import {
  readMetadata,
  simulation,
  simulationProblems,
  type SimulationForm,
} from "../model/simulation";

const statusOptions = Object.entries(statuses).map(([value, label]) => ({
  value,
  label,
}));

/** The ones made since the page opened, to open or to compare. */
function Created(props: { payments: Intent[] }) {
  const { search } = useConsoleWorkspace();
  return (
    <section>
      <SectionHeader title="Criados agora" />
      <Show
        when={props.payments.length}
        fallback={
          <p class="rounded-xl border border-dashed border-border px-4 py-8 text-center text-sm text-muted-foreground">
            Os pagamentos que você simular aparecem aqui.
          </p>
        }
      >
        <ul class="divide-y divide-border overflow-hidden rounded-xl border border-border bg-card text-sm">
          <For each={props.payments}>
            {(payment) => (
              <li>
                <Link
                  to="/admin/transactions/$intentId"
                  params={{ intentId: payment.id }}
                  search={{ org: search().org, wallet: payment.wallet_id }}
                  class="flex min-h-14 items-center justify-between gap-3 px-4 py-2 hover:bg-foreground/3 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
                >
                  <span class="min-w-0">
                    <span class="block font-medium tabular-nums">
                      {money(payment.amount_cents, payment.currency)}
                    </span>
                    <span class="block truncate font-mono text-xs text-muted-foreground">
                      {payment.external_id || shortId(payment.id)}
                    </span>
                  </span>
                  <PaymentStatus status={payment.status} />
                </Link>
              </li>
            )}
          </For>
        </ul>
      </Show>
    </section>
  );
}

/** Makes a payment in any status, for an app to try its webhooks against. */
export function Simulator(props: { wallet: Wallet }) {
  const sellers = useSellers(props.wallet);
  const { may, search } = useConsoleWorkspace();
  const create = useSimulatePayment();
  const pending = () => create.result().isPending;
  const [typed, setTyped] = createSignal<SimulationForm>({
    sellerId: "",
    amount: "10,00",
    status: "succeeded",
    order: "",
    group: "",
    metadata: "",
  });
  const [created, setCreated] = createSignal<Intent[]>([]);
  const [error, setError] = createSignal("");
  const form = () => ({
    ...typed(),
    sellerId: typed().sellerId || (sellers().data?.[0]?.id ?? ""),
  });
  const change = (part: Partial<SimulationForm>) => {
    setTyped((all) => ({ ...all, ...part }));
    setError("");
  };
  const input = () => simulation(props.wallet, sellers().data ?? [], form());
  async function submit() {
    const wanted = input();
    if (!wanted || pending()) return;
    setError("");
    await act(
      ask(
        () => create.mutateAsync(wanted),
        "Não foi possível simular. Tente de novo.",
        simulationProblems,
      ),
      {
        done: "Pagamento simulado.",
        after: (payment) => {
          setCreated((all) => [payment, ...all]);
          // The next one is another order.
          change({ order: "" });
        },
        onProblem: setError,
      },
    );
  }
  return (
    <QueryState
      query={sellers()}
      noun="os vendedores"
      skeleton={<Skeleton class="h-96 w-full rounded-xl" />}
    >
      <div class="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <form
          novalidate
          class="rounded-xl border border-border bg-card"
          onSubmit={(event) => {
            event.preventDefault();
            void submit();
          }}
        >
          <div class="grid gap-4 p-4 sm:grid-cols-2 sm:p-5">
            <div class="sm:col-span-2">
              <Show
                when={sellers().data?.length}
                fallback={
                  <Callout tone="warning" title="Falta um vendedor">
                    O pagamento precisa ser de alguém.{" "}
                    <Link
                      to="/admin/sellers"
                      search={search()}
                      class="font-medium underline underline-offset-4"
                    >
                      Conectar vendedor
                    </Link>
                  </Callout>
                }
              >
                <AccessSelect
                  caption="Vendedor"
                  disabled={pending()}
                  value={form().sellerId}
                  options={(sellers().data ?? []).map((seller) => ({
                    value: seller.id,
                    label: `${providerName(seller.provider)} ${seller.provider_user_id || shortId(seller.id)}`,
                    keywords: seller.id,
                  }))}
                  onChange={(sellerId) => change({ sellerId })}
                />
              </Show>
            </div>
            <InputLabel
              {...accessInput}
              label="Valor (R$)"
              inputmode="decimal"
              value={form().amount}
              disabled={pending()}
              error={
                form().amount.trim() && !readMoney(form().amount)
                  ? "Use um valor maior que zero, como 10,00."
                  : undefined
              }
              onInput={(event) => change({ amount: event.currentTarget.value })}
            />
            <AccessSelect
              caption="Status"
              searchable={false}
              disabled={pending()}
              value={form().status}
              options={statusOptions}
              onChange={(value) =>
                change({ status: keyIn(statuses, value) ?? "succeeded" })
              }
            />
            <InputLabel
              {...accessInput}
              label="ID do pedido (opcional)"
              maxlength={200}
              value={form().order}
              disabled={pending()}
              onInput={(event) => change({ order: event.currentTarget.value })}
            />
            <InputLabel
              {...accessInput}
              label="ID do grupo (opcional)"
              maxlength={200}
              value={form().group}
              disabled={pending()}
              hint="Um que não existe é criado."
              onInput={(event) => change({ group: event.currentTarget.value })}
            />
            <TextareaLabel
              class="sm:col-span-2 [&_textarea]:font-mono [&_textarea]:text-[13px]"
              label="Metadata (opcional)"
              placeholder='{"mesa": 12}'
              rows={4}
              value={form().metadata}
              disabled={pending()}
              error={
                readMetadata(form().metadata)
                  ? undefined
                  : 'Escreva um objeto JSON, como {"mesa": 12}.'
              }
              onInput={(event) =>
                change({ metadata: event.currentTarget.value })
              }
            />
          </div>
          <Show when={error()}>
            <Callout tone="destructive" class="mx-4 mb-4 sm:mx-5" shape="soft">
              <span role="alert">{error()}</span>
            </Callout>
          </Show>
          <div class="flex flex-wrap items-center justify-between gap-3 border-t border-border px-4 py-3 sm:px-5">
            <p class="min-w-44 flex-1 text-[13px] text-muted-foreground">
              {may("admin")
                ? "Nenhum provedor é chamado. Os webhooks da carteira são enviados."
                : "Só quem administra a carteira pode simular pagamentos."}
            </p>
            <Button
              type="submit"
              disabled={pending() || !input() || !may("admin")}
            >
              <TestTube class="size-4" />
              {pending() ? "Simulando…" : "Simular pagamento"}
            </Button>
          </div>
        </form>
        <Created payments={created()} />
      </div>
    </QueryState>
  );
}
