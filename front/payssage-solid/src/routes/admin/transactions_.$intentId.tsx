import { createFileRoute } from "@tanstack/solid-router";
import { Show } from "solid-js";
import { warm } from "@/features/admin/api/prefetch";
import {
  paymentDisputesQuery,
  paymentQuery,
  paymentRefundsQuery,
  timelineQuery,
} from "@/features/transactions/api";
import { paymentSearch } from "@/features/transactions/model/search";
import { Payment } from "@/features/transactions/ui/payment/Payment";

export const Route = createFileRoute("/admin/transactions_/$intentId")({
  validateSearch: paymentSearch,
  loader: ({ params }) => {
    warm([
      paymentQuery(params.intentId),
      timelineQuery(params.intentId),
      paymentRefundsQuery(params.intentId),
      paymentDisputesQuery(params.intentId),
    ]);
  },
  component: () => {
    const params = Route.useParams();
    return (
      <Show when={params().intentId} keyed>
        {(id) => <Payment id={id} />}
      </Show>
    );
  },
});
