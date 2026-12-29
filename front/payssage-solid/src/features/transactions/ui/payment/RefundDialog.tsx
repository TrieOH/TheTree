import type { Intent, RefundRequest } from "@trieoh/payssage-api/schemas";
import { Button, InputLabel, toast, ToggleGroup } from "@trieoh/ui-solid";
import { createSignal, For, Match, Show, Switch, untrack } from "solid-js";
import Minus from "~icons/lucide/minus";
import Plus from "~icons/lucide/plus";
import Undo from "~icons/lucide/undo-2";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { act, ask } from "@/shared/lib/act";
import { useRefund } from "../../api";
import {
  chosenItems,
  itemsLeft,
  refundable,
  type RefundableItem,
  type RefundKind,
} from "../../model/refund";
import { money, readMoney } from "../../model/transactions";

const problems = {
  "refund-in-progress":
    "Já há uma devolução em andamento neste pagamento. Espere ela terminar.",
  "refund-too-much": "O valor é maior do que ainda dá para devolver.",
  "refund-item": "Algum item já foi devolvido. Reabra o pagamento e confira.",
  "intent-status": "Este pagamento não pode mais ser devolvido.",
  "provider-rejected": "O provedor recusou a devolução.",
  "seller-revoked": "O vendedor se desconectou. Faça a devolução no provedor.",
};

function ItemQuantity(props: {
  item: RefundableItem;
  price: string;
  quantity: number;
  onChange: (quantity: number) => void;
}) {
  return (
    <li class="flex items-center gap-3 py-2">
      <span class="min-w-0 flex-1">
        <span class="block truncate">{props.item.name}</span>
        <span class="text-xs text-muted-foreground tabular-nums">
          {props.price} cada, até {props.item.left}
        </span>
      </span>
      <Button
        size="icon"
        variant="outline"
        aria-label={`Menos ${props.item.name}`}
        disabled={props.quantity <= 0}
        onClick={() => props.onChange(props.quantity - 1)}
      >
        <Minus class="size-4" />
      </Button>
      <output class="w-6 text-center tabular-nums">{props.quantity}</output>
      <Button
        size="icon"
        variant="outline"
        aria-label={`Mais ${props.item.name}`}
        disabled={props.quantity >= props.item.left}
        onClick={() => props.onChange(props.quantity + 1)}
      >
        <Plus class="size-4" />
      </Button>
    </li>
  );
}

export function RefundDialog(props: { payment: Intent; close: () => void }) {
  // As it was when the dialog opened, so the amounts stay put while typing.
  const payment = untrack(() => props.payment);
  const refund = useRefund(payment.id);
  const pending = () => refund.result().isPending;
  // One name for the whole time it is open: trying again never refunds twice.
  const key = crypto.randomUUID();
  const left = refundable(payment);
  const items = itemsLeft(payment.items);
  const amount = (cents: number) => money(cents, payment.currency);
  const [kind, setKind] = createSignal<RefundKind>("all");
  const [value, setValue] = createSignal("");
  const [quantities, setQuantities] = createSignal<Record<string, number>>({});
  const [reason, setReason] = createSignal("");
  const [error, setError] = createSignal("");
  const chosen = () => chosenItems(quantities(), items);
  const cents = () => {
    if (kind() === "all") return left;
    return kind() === "items" ? chosen().cents : (readMoney(value()) ?? 0);
  };
  const valid = () => cents() > 0 && cents() <= left;
  const kinds = [
    { value: "all" as const, label: "Tudo" },
    { value: "amount" as const, label: "Um valor" },
    ...(items.length ? [{ value: "items" as const, label: "Por item" }] : []),
  ];
  async function submit() {
    if (!valid()) return;
    setError("");
    const input: RefundRequest = {
      idempotency_key: key,
      reason: reason().trim() || undefined,
      amount_cents: kind() === "amount" ? cents() : undefined,
      items: kind() === "items" ? chosen().chosen : undefined,
    };
    await act(
      ask(
        () => refund.mutateAsync(input),
        "Não foi possível devolver. Tente de novo.",
        problems,
      ),
      {
        after: ({ status }) => {
          if (status === "failed")
            toast.error("O provedor não aceitou a devolução.");
          else
            toast.success(
              status === "pending"
                ? "Devolução pedida. Falta o provedor confirmar."
                : "Devolução feita.",
            );
          props.close();
        },
        onProblem: setError,
      },
    );
  }
  return (
    <FormDialog
      title="Devolver pagamento"
      description={`Ainda dá para devolver ${amount(left)}. O dinheiro volta ao comprador e isso não pode ser desfeito.`}
      icon={<Undo />}
      submitLabel={valid() ? `Devolver ${amount(cents())}` : "Devolver"}
      pendingLabel="Devolvendo…"
      pending={pending()}
      disabled={!valid()}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <ToggleGroup
        ariaLabel="O que devolver"
        size="md"
        shape="soft"
        items={kinds}
        value={kind()}
        onChange={(next) => {
          setKind(next);
          setError("");
        }}
      />
      <Switch>
        <Match when={kind() === "amount"}>
          <InputLabel
            {...accessInput}
            label="Valor da devolução"
            inputmode="decimal"
            placeholder="0,00"
            value={value()}
            disabled={pending()}
            error={cents() > left ? `O máximo é ${amount(left)}.` : undefined}
            onInput={(event) => setValue(event.currentTarget.value)}
          />
        </Match>
        <Match when={kind() === "items"}>
          <ul class="divide-y divide-border">
            <For each={items}>
              {(item) => (
                <ItemQuantity
                  item={item}
                  price={amount(item.price)}
                  quantity={quantities()[item.id] ?? 0}
                  onChange={(quantity) =>
                    setQuantities((all) => ({ ...all, [item.id]: quantity }))
                  }
                />
              )}
            </For>
          </ul>
        </Match>
      </Switch>
      <InputLabel
        {...accessInput}
        label="Motivo (opcional)"
        maxlength={500}
        value={reason()}
        disabled={pending()}
        hint="Fica só nos seus registros."
        onInput={(event) => setReason(event.currentTarget.value)}
      />
      <Show when={error()}>
        <p
          role="alert"
          class="text-destructive dark:text-destructive-foreground"
        >
          {error()}
        </p>
      </Show>
    </FormDialog>
  );
}
