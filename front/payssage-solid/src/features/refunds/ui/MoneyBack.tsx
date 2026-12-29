import type { Intent, Wallet } from "@trieoh/payssage-api/schemas";
import { Button, Tabs } from "@trieoh/ui-solid";
import { useSearch } from "@tanstack/solid-router";
import { createSignal, Show } from "solid-js";
import Undo from "~icons/lucide/undo-2";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { PartyFilters } from "@/features/transactions/ui/PartyFilters";
import { RefundDialog } from "@/features/transactions/ui/payment/RefundDialog";
import { keyIn } from "@/shared/lib/keys-of";
import { useChangeSearch } from "@/shared/lib/use-change-search";
import { ChoiceFilter } from "@/shared/ui/ChoiceFilter";
import { disputeStatuses, refundStatuses } from "../model/refunds";
import { FindPaymentDialog } from "./FindPaymentDialog";
import { Refunds } from "./Refunds";
import { Disputes } from "./Disputes";

const views = [
  { id: "refunds", label: "Devoluções" },
  { id: "disputes", label: "Disputas" },
] as const;

export function MoneyBack(props: { wallet: Wallet }) {
  const { may } = useConsoleWorkspace();
  const search = useSearch({ from: "/admin/refunds" });
  const change = useChangeSearch(search);
  const disputes = () => search().view === "disputes";
  const [finding, setFinding] = createSignal(false);
  const [refunding, setRefunding] = createSignal<Intent>();
  const party = () => ({
    seller_id: search().seller,
    group_id: search().group,
  });
  /** Each list has its own, so the one in the URL may be of the other. */
  const refundStatus = () => keyIn(refundStatuses, search().status);
  const disputeStatus = () => keyIn(disputeStatuses, search().status);
  const filtered = () =>
    Boolean(search().status || search().seller || search().group);
  return (
    <>
      <div class="mb-4 flex flex-wrap items-end justify-between gap-3">
        <Tabs
          ariaLabel="Devoluções ou disputas"
          items={views}
          value={disputes() ? "disputes" : "refunds"}
          onChange={(view) =>
            change({
              view: view === "disputes" ? view : undefined,
              status: undefined,
            })
          }
        />
        <Show when={may("finance")}>
          <Button onClick={() => setFinding(true)}>
            <Undo class="size-4" />
            Nova devolução
          </Button>
        </Show>
      </div>
      <div
        role="group"
        aria-label="Filtros"
        class="mb-4 flex flex-wrap gap-2 max-sm:grid max-sm:grid-cols-2"
      >
        <Show
          when={disputes()}
          fallback={
            <ChoiceFilter
              class="min-w-0 sm:w-48"
              label="Status"
              all="Todos os status"
              names={refundStatuses}
              value={refundStatus()}
              onChange={(status) => change({ status })}
            />
          }
        >
          <ChoiceFilter
            class="min-w-0 sm:w-48"
            label="Status"
            all="Todos os status"
            names={disputeStatuses}
            value={disputeStatus()}
            onChange={(status) => change({ status })}
          />
        </Show>
        <PartyFilters
          wallet={props.wallet}
          seller={search().seller}
          group={search().group}
          onChange={change}
        />
      </div>
      <Show
        when={disputes()}
        fallback={
          <Refunds
            wallet={props.wallet}
            filters={{ ...party(), status: refundStatus() }}
            filtered={filtered()}
            onRefund={setRefunding}
          />
        }
      >
        <Disputes
          wallet={props.wallet}
          filters={{ ...party(), status: disputeStatus() }}
          filtered={filtered()}
        />
      </Show>
      <Show when={finding()}>
        <FindPaymentDialog
          wallet={props.wallet}
          close={() => setFinding(false)}
          onFound={(payment) => {
            setFinding(false);
            setRefunding(payment);
          }}
        />
      </Show>
      <Show when={refunding()} keyed>
        {(payment) => (
          <RefundDialog
            payment={payment}
            close={() => setRefunding(undefined)}
          />
        )}
      </Show>
    </>
  );
}
