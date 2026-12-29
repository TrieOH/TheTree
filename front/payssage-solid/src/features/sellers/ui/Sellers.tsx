import { useSearch } from "@tanstack/solid-router";
import type { Seller, Wallet } from "@trieoh/payssage-api/schemas";
import {
  AlertModal,
  Button,
  Callout,
  EmptyState,
  type TableColumn,
} from "@trieoh/ui-solid";
import { createMemo, createSignal, Show } from "solid-js";
import Plug from "~icons/lucide/plug-zap";
import Store from "~icons/lucide/store";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { QueryState } from "@/features/admin/shell/QueryState";
import { readPeriod } from "@/features/transactions/model/period";
import { dateFilters } from "@/features/transactions/model/transactions";
import { PeriodFilter } from "@/features/transactions/ui/PeriodFilter";
import { act, ask } from "@/shared/lib/act";
import { fileSlug } from "@/shared/lib/download";
import { providerName } from "@/shared/lib/providers";
import { useChangeSearch } from "@/shared/lib/use-change-search";
import { RecordList } from "@/shared/ui/RecordList";
import { SaveFileButton } from "@/shared/ui/SaveFileButton";
import {
  sellersFile,
  useDisconnectSeller,
  useSellerReport,
  useSellers,
} from "../api";
import {
  sellerRows,
  sellerStateNames,
  sellerStateOf,
  type SellerRow,
} from "../model/seller";
import { ConnectSellerDialog } from "./ConnectSellerDialog";
import {
  createdSort,
  salesColumns,
  salesSorts,
  sellerColumns,
} from "./seller-columns";
import { SellerMenu } from "./SellerMenu";
import { TopSellers } from "./TopSellers";

function DisconnectDialog(props: { seller: Seller; close: () => void }) {
  const disconnect = useDisconnectSeller();
  async function confirm() {
    await act(
      ask(
        () => disconnect.mutateAsync(props.seller),
        "Não foi possível desconectar. Tente de novo.",
      ),
      { done: "Vendedor desconectado." },
    );
    props.close();
  }
  return (
    <AlertModal
      open
      onOpenChange={(open) => {
        if (!open) props.close();
      }}
      variant="destructive"
      title="Desconectar este vendedor?"
      description="Os pagamentos em aberto dele são cancelados e a carteira não cobra mais por ele. Para voltar, ele precisa autorizar de novo."
      confirmLabel="Desconectar"
      cancelLabel="Voltar"
      loading={disconnect.result().isPending}
      onConfirm={confirm}
    />
  );
}

export function Sellers(props: { wallet: Wallet }) {
  const { may } = useConsoleWorkspace();
  const seesMoney = () => may("finance");
  const search = useSearch({ from: "/admin/sellers" });
  const change = useChangeSearch(search);
  const period = createMemo(() => readPeriod(search()));
  const range = () => dateFilters(period());
  const sellers = useSellers(props.wallet);
  const report = useSellerReport(props.wallet, range, seesMoney);
  // Apart from the queries, whose every change would make all the rows again.
  const people = createMemo(() => sellers().data ?? []);
  const sales = createMemo(() => report().data);
  const rows = createMemo(() => sellerRows(people(), sales()));
  const [connecting, setConnecting] = createSignal(false);
  const [leaving, setLeaving] = createSignal<Seller>();
  const actions: TableColumn<SellerRow> = {
    id: "actions",
    header: <span class="sr-only">Ações</span>,
    align: "right",
    cell: ({ seller }) => (
      <Show when={may("admin")}>
        <SellerMenu
          wallet={props.wallet}
          seller={seller}
          onDisconnect={() => setLeaving(seller)}
        />
      </Show>
    ),
  };
  return (
    <>
      <Show when={seesMoney()}>
        <div class="mb-4 flex flex-wrap items-center gap-2">
          <PeriodFilter period={period()} onChange={change} />
          <Show when={rows().length}>
            <SaveFileButton
              class="sm:ml-auto"
              name={`vendedores-${fileSlug(props.wallet.name)}`}
              load={() => sellersFile(props.wallet, range())}
            />
          </Show>
        </div>
      </Show>
      <QueryState
        query={sellers()}
        noun="os vendedores"
        empty={!rows().length}
        emptyState={
          <EmptyState
            glow={false}
            icon={<Store class="size-6 text-ink" />}
            title="Nenhum vendedor nesta carteira"
            description="O vendedor é quem recebe o dinheiro, na própria conta do provedor. Conecte o primeiro para cobrar por aqui."
            action={
              <Show when={may("admin")}>
                <Button onClick={() => setConnecting(true)}>
                  <Plug class="size-4" />
                  Conectar vendedor
                </Button>
              </Show>
            }
          />
        }
      >
        <div class="grid gap-4">
          <Show when={seesMoney() && report().isError}>
            <Callout tone="warning">
              Não foi possível carregar os valores de venda. A lista de
              vendedores está completa.
            </Callout>
          </Show>
          <TopSellers rows={rows()} />
          <RecordList
            noun="vendedores"
            // Who sold in two currencies takes two rows.
            rowNoun={rows().length > people().length ? "linhas" : undefined}
            items={rows()}
            columns={[
              ...sellerColumns,
              ...(seesMoney() ? salesColumns : []),
              actions,
            ]}
            createAction={
              may("admin")
                ? {
                    label: "Conectar vendedor",
                    onClick: () => setConnecting(true),
                  }
                : undefined
            }
            statuses={sellerStateNames}
            statusOf={({ seller }) => sellerStateOf(seller)}
            status={search().state}
            onStatusChange={(state) => change({ state })}
            filterFields={[
              ({ seller }) => seller.id,
              ({ seller }) => seller.provider_user_id,
              ({ seller }) => providerName(seller.provider),
            ]}
            defaultSort={{
              field: seesMoney() ? "sales" : "created",
              direction: "desc",
            }}
            sortFields={[...(seesMoney() ? salesSorts : []), createdSort]}
            dimmed={report().isPlaceholderData}
          />
        </div>
      </QueryState>
      <Show when={connecting()}>
        <ConnectSellerDialog
          wallet={props.wallet}
          close={() => setConnecting(false)}
        />
      </Show>
      <Show when={leaving()} keyed>
        {(seller) => (
          <DisconnectDialog
            seller={seller}
            close={() => setLeaving(undefined)}
          />
        )}
      </Show>
    </>
  );
}
