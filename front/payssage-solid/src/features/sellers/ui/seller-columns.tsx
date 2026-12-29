import { Link } from "@tanstack/solid-router";
import type { Seller } from "@trieoh/payssage-api/schemas";
import type { SortField, TableColumn } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { methods, money } from "@/features/transactions/model/transactions";
import { providerName } from "@/shared/lib/providers";
import { countText, shortId } from "@/shared/lib/text";
import { rowCover } from "@/shared/ui/row-cover";
import { StatusText } from "@/shared/ui/StatusText";
import { sellerStateOf, sellerStates, type SellerRow } from "../model/seller";

const percent = (rate: number) =>
  rate.toLocaleString("pt-BR", {
    style: "percent",
    maximumFractionDigits: 1,
  });

function SellerCell(props: { seller: Seller }) {
  const { search } = useConsoleWorkspace();
  return (
    <div class="min-w-0">
      <Link
        to="/admin/transactions"
        search={{
          org: search().org,
          wallet: props.seller.wallet_id,
          seller: props.seller.id,
        }}
        title={`Ver as transações de ${props.seller.id}`}
        class={`font-mono ${rowCover}`}
      >
        {shortId(props.seller.id)}
      </Link>
      <p class="truncate text-xs text-muted-foreground">
        {providerName(props.seller.provider)}
        {props.seller.provider_user_id
          ? ` · conta ${props.seller.provider_user_id}`
          : ""}
      </p>
    </div>
  );
}

/** Who they are and whether they can be paid, which everyone may see. */
export const sellerColumns: TableColumn<SellerRow>[] = [
  {
    id: "seller",
    header: "Vendedor",
    cell: ({ seller }) => <SellerCell seller={seller} />,
  },
  {
    id: "state",
    header: "Status",
    cell: ({ seller }) => {
      const { label, tone } = sellerStates[sellerStateOf(seller)];
      return <StatusText tone={tone}>{label}</StatusText>;
    },
  },
  {
    id: "methods",
    header: "Recebe por",
    cell: ({ seller }) =>
      seller.methods.map((method) => methods[method]).join(", ") || "—",
  },
];

const Note = (props: { children: string }) => (
  <span class="block text-xs text-muted-foreground">{props.children}</span>
);
/** What they sold, for who may see the money. */
export const salesColumns: TableColumn<SellerRow>[] = [
  {
    id: "sales",
    header: "Vendas",
    align: "right",
    class: "tabular-nums",
    cell: ({ report }) => (
      <Show when={report} fallback="—">
        {(row) => (
          <>
            <span class="font-semibold">
              {money(row().sales_cents, row().currency)}
            </span>
            <Note>{countText(row().sales, "pagamento", "pagamentos")}</Note>
          </>
        )}
      </Show>
    ),
  },
  {
    id: "net",
    header: "Fica com o vendedor",
    align: "right",
    class: "tabular-nums",
    title: ({ report }) =>
      report?.net_unknown
        ? `Sem ${report.net_unknown} pagamentos que o provedor ainda não informou`
        : undefined,
    cell: ({ report }) => (
      <Show when={report} fallback="—">
        {(row) => (
          <>
            {money(row().net_cents, row().currency)}
            <Show when={row().to_release_cents > 0}>
              <Note>
                {`${money(row().to_release_cents, row().currency)} a liberar`}
              </Note>
            </Show>
          </>
        )}
      </Show>
    ),
  },
  {
    id: "refunds",
    header: "Devoluções",
    align: "right",
    class: "tabular-nums",
    cell: ({ report }) => (report ? percent(report.refund_rate) : "—"),
  },
  {
    id: "disputes",
    header: "Disputas",
    align: "right",
    class: "tabular-nums",
    cell: ({ report }) => (report ? percent(report.dispute_rate) : "—"),
  },
];

const amount = { ascLabel: "Menor valor", descLabel: "Maior valor" };
const rate = { ascLabel: "Menor taxa", descLabel: "Maior taxa" };
export const salesSorts: SortField<SellerRow>[] = [
  { key: "sales", label: "Vendas", ...amount },
  { key: "net", label: "Fica com o vendedor", ...amount },
  { key: "refunds", label: "Devoluções", ...rate },
  { key: "disputes", label: "Disputas", ...rate },
];
export const createdSort: SortField<SellerRow> = {
  key: "created",
  label: "Cadastro",
  ascLabel: "Mais antigos",
  descLabel: "Mais recentes",
};
