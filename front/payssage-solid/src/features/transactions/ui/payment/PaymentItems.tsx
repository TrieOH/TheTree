import type { Item } from "@trieoh/payssage-api/schemas";
import { ChartPanel, Table, type TableColumn } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { money } from "../../model/transactions";

export function PaymentItems(props: { items: Item[]; currency: string }) {
  const amount = (cents: number) => money(cents, props.currency);
  const columns: TableColumn<Item>[] = [
    { id: "name", header: "Item", cell: (item) => item.name },
    {
      id: "quantity",
      header: "Quantidade",
      align: "right",
      cell: (item) => (
        <>
          {item.quantity}
          <Show when={item.refunded_quantity}>
            <span class="block text-xs text-muted-foreground">
              {item.refunded_quantity} devolvidos
            </span>
          </Show>
        </>
      ),
    },
    {
      id: "total",
      header: "Total",
      align: "right",
      cell: (item) => amount(item.quantity * item.unit_price_cents),
    },
  ];
  return (
    <ChartPanel title="Itens do pedido">
      <Table
        items={props.items}
        columns={columns}
        caption="Itens do pedido"
        class="tabular-nums"
      />
    </ChartPanel>
  );
}
