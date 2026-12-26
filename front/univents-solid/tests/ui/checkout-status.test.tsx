import { captureArtifact, expectNoDiagnostics } from "@solidjs/diagnostics";
import { cleanup, fireEvent, render, screen } from "@solidjs/testing-library";
import { createSignal, flush } from "solid-js";
import { afterEach, describe, expect, it, vi } from "vitest";
import CheckoutPage from "@/features/purchases/ui/CheckoutPage";
import { reservationSeconds } from "@/features/purchases/model/reservation";
import type { Purchase } from "@trieoh/univents-api/schemas";

const download = vi.hoisted(() => vi.fn());
vi.mock("@/features/purchases/model/purchase-receipt", async (original) => ({
  ...(await original<typeof import("@/features/purchases/model/purchase-receipt")>()),
  downloadPurchaseReceipt: download,
}));


vi.mock("@trieoh/front-core-solid", async (original) => ({
  ...(await original<typeof import("@trieoh/front-core-solid")>()),
  useQuery: (options: () => { queryKey: readonly unknown[] }) => () =>
    options().queryKey[1] === "catalog" ? catalogState() : { data: event, isPending: false },
}));
vi.mock("@tanstack/solid-router", () => ({
  Link: (props: any) => (
    <a
      href={
        props.to === "/events/$slug"
          ? `/events/${props.params.slug}?edition=${props.search.edition}`
          : props.to
      }
    >
      {props.children}
    </a>
  ),
}));
vi.mock("qrcode", () => ({
  default: { toDataURL: vi.fn(async () => "data:image/png;base64,preview") },
}));
const catalog = {
  "ticket:preview-ticket": { name: "Ingresso participante" },
  "product:preview-product": { name: "Camiseta" },
};
const [catalogState, setCatalogState] = createSignal<{
  data: typeof catalog | undefined;
  isPending: boolean;
}>({ data: catalog, isPending: false });
const event = {
  slug: "semana",
  name: "Semana Acadêmica",
  editionId: "preview-edition",
};
const previewItems = [
  {
    id: "preview-ticket",
    type: "ticket",
    name: "Ingresso participante",
    price_cents: 8000,
    quantity: 1,
    stock: 100,
  },
  {
    id: "preview-product",
    type: "product", productId: "p",
    name: "Camiseta do evento · M",
    price_cents: 4500,
    quantity: 1,
    stock: 20,
  },
] as const;
function testPurchase(status: Purchase["status"]): Purchase {
  return {
    purchase_id: "preview-purchase",
    edition_id: "preview-edition",
    status,
    total_cents: 12500,
    currency: "BRL",
    status_reason: null,
    payer_email: null,
    payssage_intent_id: null,
    payment_method: "pix",
    qr_code_base64: null,
    qr_code: "UNIVENTS-PREVIA-SEM-VALOR-DE-PAGAMENTO",
    created_at: new Date().toISOString(),
    expires_at: new Date(Date.now() + 10 * 60 * 1000).toISOString(),
    items: previewItems.map((item) => ({
      item_type: item.type,
      item_id: item.id,
      quantity: item.quantity,
      unit_price_cents: item.price_cents,
    })),
  };
}

afterEach(() => {
  cleanup();
  setCatalogState({ data: catalog, isPending: false });
  download.mockClear();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("checkout status", () => {
  it("hides the Pix at the deadline, asks the server, and still accepts approval", async () => {
    const { artifact } = await captureArtifact(
      async () => {
        vi.useFakeTimers();
        const now = Date.parse("2026-11-23T12:00:00Z");
        vi.setSystemTime(now);
        const purchase = {
          ...testPurchase("pending"),
          expires_at: new Date(now + 2000).toISOString(),
        };
        const refresh = vi.fn();
        let approve!: () => void;
        render(() => {
          const [status, setStatus] =
            createSignal<Purchase["status"]>("pending");
          approve = () => setStatus("approved");
          return (
            <CheckoutPage
              purchase={{ ...purchase, status: status() }}
              onRefresh={refresh}
            />
          );
        });
        expect(screen.getByRole("timer")).toHaveTextContent("00:02");
        expect(
          screen.getByRole("link", { name: "Acompanhar minhas compras" }),
        ).toBeInTheDocument();
        await vi.advanceTimersByTimeAsync(2100);
        expect(
          screen.getByRole("heading", { name: "Prazo do Pix encerrado" }),
        ).toBeInTheDocument();
        expect(screen.queryByRole("timer")).not.toBeInTheDocument();
        expect(screen.queryByText(purchase.qr_code!)).not.toBeInTheDocument();
        expect(refresh).toHaveBeenCalledTimes(1);
        approve();
        flush();
        expect(
          screen.getByRole("heading", { name: "Pedido confirmado" }),
        ).toBeInTheDocument();
        expect(
          screen.getByRole("link", { name: "Ver minhas compras" }),
        ).toBeInTheDocument();
        cleanup();
  setCatalogState({ data: catalog, isPending: false });
  download.mockClear();
        expect(vi.getTimerCount()).toBe(0);
      },
      { scenario: "checkout-pix-deadline-then-approved" },
    );
    expectNoDiagnostics(artifact);
  });
  it("links to the original edition after failure without exposing provider internals", () => {
    render(() => (
      <CheckoutPage
        purchase={{
          ...testPurchase("failed"),
          status_reason: "provider_internal_error",
        }}
      />
    ));
    expect(
      screen.getByRole("link", { name: "Conferir ingressos novamente" }),
    ).toHaveAttribute("href", "/events/semana?edition=preview-edition");
    expect(
      screen.queryByText(/provider_internal_error/),
    ).not.toBeInTheDocument();
  });
  it("offers recovery when clipboard copying fails", async () => {
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText: vi.fn().mockRejectedValue(new Error("denied")) },
    });
    render(() => <CheckoutPage purchase={testPurchase("pending")} />);
    fireEvent.click(screen.getByRole("button", { name: /Copiar/ }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Não foi possível copiar",
    );
    expect(screen.queryByText("Copiado")).not.toBeInTheDocument();
  });
});
it("keeps an invalid deadline unknown", () => {
  expect(reservationSeconds("not-a-date", Date.now())).toBeNull();
});

it.each([true, false])("waits for catalog settlement before downloading (success: %s)", async (success) => {
  const purchase = testPurchase("approved");
  setCatalogState({ data: undefined, isPending: true });
  render(() => <CheckoutPage purchase={purchase} />);
  const button = screen.getByRole("button", { name: "Preparando recibo…" });
  expect(button).toBeDisabled();
  await fireEvent.click(button);
  expect(download).not.toHaveBeenCalled();
  setCatalogState({ data: success ? catalog : undefined, isPending: false });
  flush();
  await fireEvent.click(screen.getByRole("button", { name: "Baixar recibo" }));
  expect(download).toHaveBeenCalledExactlyOnceWith(purchase, success ? catalog : {}, event);
});
