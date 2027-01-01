import type { Wallet, WalletKey } from "@trieoh/payssage-api/schemas";
import {
  AlertModal,
  Button,
  EmptyState,
  Switch,
  type TableColumn,
} from "@trieoh/ui-solid";
import { createMemo, createSignal, Show } from "solid-js";
import Ban from "~icons/lucide/ban";
import Key from "~icons/lucide/key-round";
import Plus from "~icons/lucide/plus";
import { QueryState } from "@/features/admin/shell/QueryState";
import { agoText, dateText, dateTimeText } from "@/shared/lib/dates";
import { RecordList } from "@/shared/ui/RecordList";
import { StatusText } from "@/shared/ui/StatusText";
import { act, ask } from "@/shared/lib/act";
import { useChangeKey, useKeys, useRevokeKey } from "../api";
import { CreateKeyDialog } from "./CreateKeyDialog";

const KeyName = (props: { item: WalletKey }) => (
  <div class="min-w-0">
    <p class="max-w-64 truncate font-medium" title={props.item.name}>
      {props.item.name}
    </p>
    <p class="font-mono text-xs text-muted-foreground">{props.item.prefix}…</p>
  </div>
);
const LastUse = (props: { item: WalletKey }) => (
  <Show
    when={props.item.last_used_at}
    fallback={<span class="text-muted-foreground">Nunca usada</span>}
  >
    {(at) => <time title={dateTimeText(at())}>{agoText(at())}</time>}
  </Show>
);

export function Keys(props: { wallet: Wallet }) {
  const query = useKeys(props.wallet);
  const change = useChangeKey(props.wallet);
  const revoke = useRevokeKey(props.wallet);

  const [creating, setCreating] = createSignal(false);
  const [leaving, setLeaving] = createSignal<WalletKey>();
  const [status, setStatus] = createSignal<"active" | "revoked">();

  // Apart from the query, whose every change would make all the rows again.
  const keys = createMemo(() => query().data ?? []);

  const setRefunds = (key: WalletKey, canRefund: boolean) =>
    act(
      ask(
        () => change.mutateAsync({ id: key.id, canRefund }),
        "Não foi possível mudar. Tente de novo.",
      ),
      {
        done: canRefund
          ? `${key.name} pode devolver pagamentos.`
          : `${key.name} não devolve mais pagamentos.`,
      },
    );

  async function confirm(key: WalletKey) {
    await act(
      ask(
        () => revoke.mutateAsync(key.id),
        "Não foi possível revogar. Tente de novo.",
      ),
      { done: "Chave revogada." },
    );
    setLeaving(undefined);
  }

  const columns: TableColumn<WalletKey>[] = [
    { id: "name", header: "Chave", cell: (item) => <KeyName item={item} /> },
    {
      id: "status",
      header: "Status",
      class: "tabular-nums",
      cell: (item) => (
        <Show
          when={item.revoked_at}
          fallback={<StatusText tone="good">Em uso</StatusText>}
        >
          {(at) => (
            <StatusText tone="off" class="text-muted-foreground">
              Revogada em {dateText(at())}
            </StatusText>
          )}
        </Show>
      ),
    },
    {
      id: "refund",
      header: "Devolve pagamentos",
      cell: (item) => (
        <Show
          when={!item.revoked_at}
          fallback={<span class="text-muted-foreground">—</span>}
        >
          <Switch
            aria-label={`${item.name} pode devolver pagamentos`}
            checked={item.can_refund}
            onChange={(checked) => void setRefunds(item, checked)}
          />
        </Show>
      ),
    },
    {
      id: "used",
      header: "Último uso",
      cell: (item) => <LastUse item={item} />,
    },
    {
      id: "created",
      header: "Criada em",
      class: "tabular-nums",
      cell: (item) => dateText(item.created_at),
    },
    {
      id: "revoke",
      header: <span class="sr-only">Ações</span>,
      align: "right",
      cell: (item) => (
        <Show when={!item.revoked_at}>
          <Button
            size="sm"
            variant="ghost"
            class="text-muted-foreground"
            aria-label={`Revogar ${item.name}`}
            onClick={() => setLeaving(item)}
          >
            <Ban class="size-4" />
            Revogar
          </Button>
        </Show>
      ),
    },
  ];
  return (
    <>
      <QueryState
        query={query()}
        noun="as chaves"
        empty={!keys().length}
        emptyState={
          <EmptyState
            glow={false}
            icon={<Key class="size-6 text-ink" />}
            title="Nenhuma chave nesta carteira"
            description="Com uma chave, o seu servidor cria pagamentos e lê o que acontece nesta carteira."
            action={
              <Button onClick={() => setCreating(true)}>
                <Plus class="size-4" />
                Nova chave
              </Button>
            }
          />
        }
      >
        <RecordList
          noun="chaves"
          items={keys()}
          columns={columns}
          createAction={{
            label: "Nova chave",
            onClick: () => setCreating(true),
          }}
          statuses={{ active: "Em uso", revoked: "Revogadas" }}
          statusOf={(key) => (key.revoked_at ? "revoked" : "active")}
          status={status()}
          onStatusChange={setStatus}
          filterFields={["name", "prefix"]}
          defaultSort={{ field: "created_at", direction: "desc" }}
          sortFields={[
            {
              key: "created_at",
              label: "Criação",
              ascLabel: "Mais antigas",
              descLabel: "Mais recentes",
            },
            {
              key: "last_used_at",
              label: "Último uso",
              ascLabel: "Mais antigo",
              descLabel: "Mais recente",
            },
            {
              key: "name",
              label: "Nome",
              ascLabel: "A a Z",
              descLabel: "Z a A",
            },
          ]}
        />
      </QueryState>
      <Show when={creating()}>
        <CreateKeyDialog
          wallet={props.wallet}
          close={() => setCreating(false)}
        />
      </Show>
      <Show when={leaving()} keyed>
        {(key) => (
          <AlertModal
            open
            onOpenChange={(open) => {
              if (!open) setLeaving(undefined);
            }}
            variant="destructive"
            title={`Revogar ${key.name}?`}
            description="Os apps que usam esta chave param de funcionar na hora, e ela não volta."
            confirmLabel="Revogar"
            cancelLabel="Voltar"
            loading={revoke.result().isPending}
            onConfirm={() => confirm(key)}
          />
        )}
      </Show>
    </>
  );
}
