import type { JSX } from "@solidjs/web";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@solidjs/testing-library";
import { flush } from "solid-js";
import { afterEach, expect, it, vi } from "vitest";
import { cart, type CartItem } from "@/features/products/model/cart";
import { Route } from "@/routes/events/$slug/checkout";

const submit = vi.hoisted(() => vi.fn());
const stream = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/solid-router", async (original) => ({
  ...(await original<typeof import("@tanstack/solid-router")>()),
  createFileRoute: () => (options: unknown) => ({
    options,
    useParams: () => () => ({ slug: "festival" }),
    useSearch: () => () => ({ edition: "ed" }),
    useNavigate: () => vi.fn(),
  }),
  Link: (props: { children?: JSX.Element }) => (
    <a href="#store">{props.children}</a>
  ),
}));
vi.mock("@/features/auths/lib/route-guard", () => ({ requireAuth: vi.fn() }));
vi.mock("@trieoh/identityx-sdk-ts-solid", () => ({
  useAuth: () => ({
    auth: { profile: () => ({ id: "actor", email: "buyer@example.org" }) },
  }),
}));
vi.mock("@/features/purchases/api", () => ({
  checkoutPageQueryOptions: () => ({ checkout: true }),
}));
vi.mock("@/features/purchases/api/mutations", () => ({
  useCreateCheckoutMutation: () => ({ mutateAsync: submit }),
}));
vi.mock("@/features/products/hooks/use-inventory-stream", () => ({
  useInventoryStream: stream,
}));
vi.mock("@/features/purchases/api/review-cart", () => ({
  reviewCart: async (_id: string, items: CartItem[]) => ({
    items,
    changed: false,
  }),
}));
vi.mock("@trieoh/front-core-solid", async (original) => ({
  ...(await original<typeof import("@trieoh/front-core-solid")>()),
  useQuery: (options: () => { checkout?: boolean }) => () => ({
    data: options().checkout
      ? {
          edition: { id: "ed" },
          event: { slug: "festival", full_name: "Festival" },
          heldTicket: null,
        }
      : null,
  }),
}));

afterEach(() => {
  cleanup();
  cart.clear("ed");
  flush();
});

it("lets the buyer finish with products after an incomplete gift ticket sells out", async () => {
  const Page = Route.options.component as () => JSX.Element;
  await (Page as typeof Page & { preload?: () => Promise<void> }).preload?.();
  cart.replace("ed", [
    {
      id: "t",
      name: "Ingresso",
      type: "ticket",
      stock: 1,
      price_cents: 0,
      quantity: 1,
    },
    {
      id: "p",
      name: "Brinde",
      type: "product", productId: "p",
      stock: 2,
      price_cents: 0,
      quantity: 1,
    },
  ]);
  flush();
  submit.mockResolvedValue({ purchase_id: "order", ws_token: "token" });
  render(() => <Page />);
  await screen.findByText("Finalizar pedido gratuito");
  fireEvent.click(document.getElementById("gift-switch")!);
  await screen.findByPlaceholderText("Nome completo");
  fireEvent.click(screen.getByText("Finalizar pedido gratuito"));
  await screen.findByText("Informe o nome de quem receberá o ingresso.");
  expect(submit).not.toHaveBeenCalled();

  const reduced = cart.applyStock(
    "ed",
    new Map([["t", { id: "t", item_type: "ticket", stock: 0 }]]),
  );
  expect(reduced).toBe(true);
  stream.mock.calls[0]![2].onCartReduced();
  fireEvent.click(await screen.findByText("Conferi o pedido, continuar"));
  expect(screen.queryByPlaceholderText("Nome completo")).toBeNull();
  fireEvent.click(await screen.findByText("Finalizar pedido gratuito"));
  await waitFor(() => expect(submit).toHaveBeenCalledOnce());
  expect(submit.mock.calls[0]![0].data.items).toEqual([
    { item_type: "product", item_id: "p", quantity: 1 },
  ]);
});
