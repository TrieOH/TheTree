import { createEffect, createSignal, onCleanup } from "solid-js";
import { useInventoryStream } from "@/features/products/hooks/use-inventory-stream";
import { cart, type CartItem } from "@/features/products/model/cart";
import { reviewCart } from "../api/review-cart";

type ReviewState = "checking" | "ready" | "changed" | "failed";

function sameOrder(before: CartItem[], current: CartItem[]) {
  return (
    before.length === current.length &&
    before.every((item, index) => {
      const latest = current[index];
      return (
        latest.id === item.id &&
        latest.type === item.type &&
        latest.quantity === item.quantity &&
        latest.price_cents === item.price_cents &&
        latest.name === item.name
      );
    })
  );
}

export function useCheckoutReview(
  editionId: string,
  submitting: () => boolean,
) {
  const [state, setState] = createSignal<ReviewState>("checking");
  let active: AbortController | undefined;
  let disposed = false;
  onCleanup(() => {
    disposed = true;
    active?.abort();
  });

  useInventoryStream(() => (submitting() ? "" : editionId), [], {
    onCartReduced() {
      active?.abort();
      active = undefined;
      setState("changed");
    },
  });

  async function check() {
    const items = cart.items(editionId);
    if (disposed || active || submitting() || !items.length) return;
    const request = new AbortController();
    active = request;
    setState("checking");
    try {
      const result = await reviewCart(editionId, items, request.signal);
      if (request.signal.aborted) return;
      const current = cart.items(editionId);
      if (current !== items && !sameOrder(items, current)) {
        setState("changed");
        return;
      }

      // A newer stock count alone does not change what the buyer approved.
      if (!result.changed && current !== items) {
        result.items = result.items.map((item, index) =>
          current[index].stock === items[index].stock
            ? item
            : { ...item, stock: current[index].stock },
        );
      }
      if (
        result.changed ||
        result.items.some((item, index) => item !== current[index])
      ) {
        cart.replace(editionId, result.items);
      }
      if (result.changed || !result.items.length) {
        setState("changed");
        return;
      }
      setState("ready");
      return result.items;
    } catch {
      if (!request.signal.aborted) setState("failed");
    } finally {
      if (active === request) active = undefined;
    }
  }

  createEffect(
    () => undefined,
    () => {
      void check();
    },
  );
  return { state, check };
}
