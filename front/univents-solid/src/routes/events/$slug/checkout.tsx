import {
  AlertModal,
  Button,
  InputLabel,
  Switch,
  MultiStepStepper,
} from "@trieoh/ui-solid";
import { classifyError } from "@/shared/lib/service-error";
import { editionSearch } from "@/features/editions/model/public-edition";
import { appSessionStorage } from "@/shared/lib/browser-storage";
import { createFileRoute, Link } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Show, createSignal, untrack, type Component } from "solid-js";
import CheckRaw from "~icons/lucide/check";
import GiftRaw from "~icons/lucide/gift";
import LockRaw from "~icons/lucide/lock";
import MailRaw from "~icons/lucide/mail";
import ShieldCheckRaw from "~icons/lucide/shield-check";
import AlertTriangleRaw from "~icons/lucide/alert-triangle";
import { useCheckoutReview } from "@/features/purchases/hooks/use-checkout-review";
import { cart as cartStore, type CartItem } from "@/features/products/model/cart";
import { useCart } from "@/features/products/hooks/use-cart";
import { useCreateCheckoutMutation } from "@/features/purchases/api/mutations";
import {
  checkoutRequest,
  type CheckoutPayment,
} from "@/features/purchases/model/checkout";
import { requireAuth } from "@/features/auths/lib/route-guard";
import { myTicketQueryOptions } from "@/features/tickets/api";
import {
  checkoutPageQueryOptions,
  type CheckoutPageData,
} from "@/features/purchases/api";
import { OrderSummary } from "@/features/payments/ui/checkout/OrderSummary";
import { PaymentProviderSelector } from "@/features/payments/ui/PaymentProviderSelector";
import { PageNotice } from "@/shared/ui/PageNotice";
import { QueryBoundary } from "@/shared/ui/QueryBoundary";

const LucideCheck = CheckRaw as Component<{ class?: string }>;
const LucideGift = GiftRaw as Component<{ class?: string }>;
const LucideLock = LockRaw as Component<{ class?: string }>;
const LucideMail = MailRaw as Component<{ class?: string }>;
const LucideShieldCheck = ShieldCheckRaw as Component<{ class?: string }>;
const LucideAlertTriangle = AlertTriangleRaw as Component<{ class?: string }>;

export const Route = createFileRoute("/events/$slug/checkout")({
  beforeLoad: requireAuth,
  validateSearch: editionSearch,
  component: CheckoutPage,
});

function CheckoutPage() {
  const params = Route.useParams();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const submitCheckoutMutation = useCreateCheckoutMutation();
  const { auth } = useAuth();
  const [submitting, setSubmitting] = createSignal(false);
  const [submitError, setSubmitError] = createSignal<string>();
  const [checkPurchases, setCheckPurchases] = createSignal(false);
  const dataQuery = useQuery<CheckoutPageData | null>(() =>
    checkoutPageQueryOptions(params().slug, search().edition),
  );

  const submitCheckout = async (
    loaded: CheckoutPageData,
    items: CartItem[],
    payment?: CheckoutPayment,
    gift?: { name: string; email: string },
  ) => {
    if (submitting()) return;
    setSubmitError(undefined);
    setCheckPurchases(false);
    const actor = auth.profile();
    if (!actor?.id || !actor.email) {
      setSubmitError("Complete sua conta antes de comprar.");
      return;
    }
    setSubmitting(true);
    try {
      const result = await submitCheckoutMutation.mutateAsync({
        editionId: loaded.edition.id,
        data: checkoutRequest(
          items,
          { id: actor.id, email: actor.email },
          payment,
          gift,
        ),
      });
      appSessionStorage.set(
        `purchase-ws:${result.purchase_id}`,
        result.ws_token,
      );
      appSessionStorage.setJson(`purchase-event:${loaded.edition.id}`, {
        slug: loaded.event.slug,
        name: loaded.event.full_name,
        editionId: loaded.edition.id,
        editionName: loaded.edition.name,
        contactEmail: loaded.event.contact_email,
      });
      cartStore.clear(loaded.edition.id);
      await navigate({
        to: "/checkouts/$purchaseId",
        params: { purchaseId: result.purchase_id },
      });
    } catch (error) {
      const failure = classifyError(
        error instanceof Error ? (error.cause ?? error) : error,
      );
      if (failure.status === 409) {
        setSubmitError(
          "Algum item ou condição do pedido mudou. Volte ao evento e revise seu carrinho.",
        );
      } else if (failure.status === 400 && payment) {
        setSubmitError(
          "Não foi possível iniciar o pagamento. Confira os dados e tente novamente ou escolha outra forma de pagamento.",
        );
      } else {
        setCheckPurchases(true);
        setSubmitError(
          "Não conseguimos verificar se o pedido foi criado. Veja suas compras antes de tentar novamente.",
        );
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <QueryBoundary
      query={dataQuery}
      what="o checkout"
      skeleton={<CheckoutSkeleton />}
      notFound={<PageNotice title="Evento indisponível." />}
    >
      {(data) => (
        // Keyed: the form snapshots its edition once, so another event must
        // rebuild it.
        <Show
          when={data()}
          keyed
          fallback={<PageNotice title="Evento indisponível." />}
        >
          {(loaded) => (
            <CheckoutForm
              editionId={loaded.edition.id}
              eventName={loaded.event.full_name}
              slug={loaded.event.slug}
              submitting={submitting()}
              submitError={submitError()}
              checkPurchases={checkPurchases()}
              contactEmail={loaded.event.contact_email ?? undefined}
              heldTicket={Boolean(loaded.heldTicket)}
              payssagePublicKey={loaded.event.payssage_public_key ?? undefined}
              submit={(items, payment, gift) =>
                submitCheckout(loaded, items, payment, gift)
              }
            />
          )}
        </Show>
      )}
    </QueryBoundary>
  );
}

/** The form's header and its two columns (summary, payment) at the loaded sizes. */
function CheckoutSkeleton() {
  return (
    <div class="mx-auto w-full max-w-6xl px-4 pb-24 pt-6 sm:px-6 md:pb-36 md:pt-12">
      <div class="mb-6 space-y-3 border-b border-border pb-5 md:mb-8 md:pb-6">
        <div class="h-6 w-48 animate-pulse rounded bg-muted" />
        <div class="h-8 w-56 animate-pulse rounded bg-muted" />
        <div class="h-4 w-64 animate-pulse rounded bg-muted" />
      </div>
      <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_25rem] lg:gap-8">
        <div class="h-64 animate-pulse rounded-md bg-muted" />
        <div class="h-80 animate-pulse rounded-md bg-muted" />
      </div>
    </div>
  );
}

function CheckoutForm(props: {
  editionId: string;
  eventName: string;
  slug: string;
  submitting: boolean;
  submitError?: string;
  checkPurchases?: boolean;
  contactEmail?: string;
  heldTicket: boolean;
  payssagePublicKey?: string;
  submit: (
    items: CartItem[],
    payment?: CheckoutPayment,
    gift?: { name: string; email: string },
  ) => Promise<void>;
}) {
  const editionId = untrack(() => props.editionId);
  const cart = useCart(editionId);
  const review = useCheckoutReview(editionId, () => props.submitting);
  const navigate = Route.useNavigate();
  const [giftSelected, setGift] = createSignal(false);
  const hasTicket = () => cart.items().some((item) => item.type === "ticket");
  const gift = () => hasTicket() && giftSelected();
  const [giftName, setGiftName] = createSignal("");
  const [giftEmail, setGiftEmail] = createSignal("");
  const [attempted, setAttempted] = createSignal(false);
  const [leaveOpen, setLeaveOpen] = createSignal(false);
  const nameError = () =>
    gift() && !giftName().trim()
      ? "Informe o nome de quem receberá o ingresso."
      : undefined;
  const emailError = () =>
    gift() && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(giftEmail().trim())
      ? "Informe um e-mail válido para entregar o ingresso."
      : undefined;
  const ticketError = () => hasTicket() && heldTicket() && !gift();
  const validate = () => {
    setAttempted(true);
    if (nameError() || emailError() || ticketError()) {
      document
        .getElementById(
          ticketError()
            ? "gift-switch"
            : nameError()
              ? "gift-name"
              : "gift-email",
        )
        ?.focus();
      return false;
    }
    return !props.submitting && review.state() === "ready" && cart.items().length > 0;
  };
  const returnToEvent = () => {
    void navigate({
      to: "/events/$slug",
      params: { slug: props.slug },
      search: { edition: props.editionId },
    });
  };

  const totalCents = cart.total;

  // Ticket query to show held-ticket warning
  const ticketQuery = useQuery(() => ({
    ...myTicketQueryOptions(untrack(() => props.editionId)),
  }));
  const paymentUnavailable = () => totalCents() > 0 && !props.payssagePublicKey;
  const heldTicket = () => props.heldTicket || Boolean(ticketQuery().data);

  const empty = () => (
    <div class="mx-auto flex min-h-[70vh] max-w-lg flex-col items-center justify-center gap-4 px-4 text-center">
      <h1 class="text-xl font-semibold">Seu carrinho está vazio</h1>
      <p class="text-sm text-muted-foreground">
        Volte à loja para conferir os itens disponíveis.
      </p>
      <Link
        to="/events/$slug/store"
        search={{ tab: "products", edition: props.editionId }}
        params={{ slug: props.slug }}
        class="inline-flex h-9 items-center justify-center bg-primary px-4 text-sm font-medium text-primary-foreground"
      >
        Voltar aos produtos
      </Link>
    </div>
  );

  const handleSubmitPayment = async (payment?: CheckoutPayment) => {
    if (!validate()) return;
    const recipient = gift()
      ? { name: giftName().trim(), email: giftEmail().trim() }
      : undefined;
    const items = await review.check();
    if (!items || props.submitting) return;
    await props.submit(items, payment, recipient);
  };

  return (
    <Show when={cart.items().length > 0} fallback={empty()}>
      <div class="mx-auto w-full max-w-6xl px-4 pb-24 pt-6 sm:px-6 md:pb-24 lg:pb-8 lg:pt-4">
        {/* Header + stepper */}
        <div class="mb-6 border-b border-border pb-5 lg:mb-4 lg:pb-3">
          <MultiStepStepper
            steps={[
              { title: "Conferir pedido" },
              { title: totalCents() === 0 ? "Confirmação" : "Pagamento" },
            ]}
            currentStep={0}
            class="mb-3 max-w-lg"
          />
          <h1 class="text-2xl font-bold tracking-tight sm:text-3xl">
            Finalizar compra
          </h1>
          <p class="mt-1 text-sm text-muted-foreground">
            Confira seu pedido para {props.eventName}.
          </p>
        </div>

        <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_25rem] lg:gap-5">
          <div class="space-y-4 lg:space-y-3">
            {/* Order summary */}
            <section class="rounded-md border border-border bg-card p-4 shadow-sm sm:p-5 lg:p-4">
              <OrderSummary
                items={cart.items()}
                totalCents={totalCents()}
                title="Seu pedido"
              />
              <a
                href="#payment-section"
                class="mt-3 inline-flex min-h-11 items-center text-sm font-medium text-primary underline underline-offset-4 md:hidden"
              >
                {paymentUnavailable()
                  ? "Ver opções do evento"
                  : totalCents() === 0
                    ? "Ir para confirmação"
                    : "Ir para pagamento"}
              </a>
            </section>

            {/* Gift section */}
            <Show when={hasTicket()}>
              <section class="rounded-md border border-border bg-card p-4 shadow-sm sm:p-5 lg:p-4">
                <Show when={ticketError()}>
                  <div class="mb-5 flex gap-3 border-l-2 border-amber-500 bg-amber-500/10 p-4 text-sm text-amber-800 dark:text-amber-200">
                    <LucideAlertTriangle class="mt-0.5 size-4 shrink-0" />
                    <p id="ticket-error">
                      Você já possui um ingresso. Para comprar outro, marque
                      abaixo que ele é um presente.
                    </p>
                  </div>
                </Show>

                <div class="flex items-center gap-4">
                  <LucideGift class="size-5 shrink-0 text-primary" />
                  <label for="gift-switch" class="flex-1 cursor-pointer">
                    <span class="block font-semibold">
                      Este ingresso é um presente?
                    </span>
                    <span class="block text-sm text-muted-foreground">
                      Enviaremos o ingresso para quem você escolher.
                    </span>
                  </label>
                  <Switch
                    id="gift-switch"
                    checked={gift()}
                    onChange={setGift}
                    disabled={props.submitting}
                    aria-describedby={ticketError() ? "ticket-error" : undefined}
                  />
                </div>

                <Show when={gift()}>
                  <div class="mt-3 grid grid-cols-1 gap-3 border-t border-border pt-3 sm:grid-cols-2">
                    <InputLabel
                      id="gift-name"
                      label="Nome de quem vai receber"
                      required
                      disabled={props.submitting}
                      error={attempted() ? nameError() : undefined}
                      value={giftName()}
                      onInput={(e) => setGiftName(e.currentTarget.value)}
                      placeholder="Nome completo"
                    />
                    <InputLabel
                      id="gift-email"
                      type="email"
                      label="E-mail para entrega"
                      required
                      disabled={props.submitting}
                      error={attempted() ? emailError() : undefined}
                      autocomplete="email"
                      value={giftEmail()}
                      onInput={(e) => setGiftEmail(e.currentTarget.value)}
                      placeholder="presente@exemplo.com"
                    />
                    <p class="flex items-center gap-2 text-xs text-muted-foreground sm:col-span-2">
                      <LucideMail class="size-3.5 shrink-0" /> O presenteado
                      receberá as instruções após a confirmação
                      {totalCents() === 0 ? "." : " do pagamento."}
                    </p>
                  </div>
                </Show>
              </section>
            </Show>
          </div>

          {/* Payment sidebar */}
          <section
            id="payment-section"
            class="scroll-mt-20 overflow-hidden rounded-md border border-primary/20 bg-card shadow-md shadow-primary/5 lg:sticky lg:top-6"
          >
            <div class="border-b border-border bg-primary/5 p-5 lg:p-4">
              <div class="mb-2 flex items-center gap-2 text-primary">
                <Show
                  when={totalCents() === 0}
                  fallback={<LucideLock class="size-4" />}
                >
                  <LucideCheck class="size-4" />
                </Show>
                <span class="text-xs font-bold uppercase tracking-wider">
                  Finalizar compra
                </span>
              </div>
              <h2 class="text-lg font-bold sm:text-xl">
                {paymentUnavailable()
                  ? "Pagamento indisponível"
                  : totalCents() === 0
                    ? "Confirme seu pedido"
                    : "Como você prefere pagar?"}
              </h2>
              <Show when={!paymentUnavailable()}>
                <p class="mt-1 text-sm text-muted-foreground">
                  {totalCents() === 0
                    ? "Nenhum dado de pagamento será necessário."
                    : "Escolha uma opção para continuar com segurança."}
                </p>
              </Show>
            </div>

            <div class="p-5 lg:p-4">
              <Show when={props.submitError}>
                <div
                  role="alert"
                  class="mb-3 space-y-1 border-l-2 border-destructive bg-destructive/5 px-3 py-2 text-sm"
                >
                  <p class="font-semibold">Confira antes de continuar</p>
                  <p>{props.submitError}</p>
                  <Show when={props.checkPurchases}>
                    <Link
                      to="/profile"
                      search={{ tab: "purchases" }}
                      class="text-sm underline underline-offset-4"
                    >
                      Ver minhas compras
                    </Link>
                  </Show>
                </div>
              </Show>
              <Show
                when={review.state() === "ready"}
                fallback={
                  <Show
                    when={review.state() !== "checking"}
                    fallback={<p role="status">Conferindo preços e disponibilidade…</p>}
                  >
                    <p role="alert" class="mb-3 text-sm">
                      {review.state() === "failed"
                        ? "Não foi possível conferir os preços e o estoque. Nenhum pedido foi enviado."
                        : "Seu pedido mudou. Confira os itens, as quantidades e o novo total antes de continuar."}
                    </p>
                    <Button class="w-full" type="button" onClick={() => void review.check()}>
                      {review.state() === "failed" ? "Tentar novamente" : "Conferi o pedido, continuar"}
                    </Button>
                  </Show>
                }
              >
                <Show
                  when={totalCents() === 0}
                  fallback={
                    <Show
                      when={props.payssagePublicKey}
                      fallback={
                        <div class="space-y-3 text-sm">
                          <p class="text-muted-foreground">
                            A organização ainda não habilitou os pagamentos deste
                            evento.
                          </p>
                          <Show when={props.contactEmail}>
                            <a
                              href={`mailto:${props.contactEmail}`}
                              class="block underline underline-offset-4"
                            >
                              Falar com a organização
                            </a>
                          </Show>
                        </div>
                      }
                    >
                      <PaymentProviderSelector
                        disabled={props.submitting || ticketError()}
                        beforeSelect={validate}
                        amount={totalCents()}
                        sellerPublicKey={props.payssagePublicKey ?? ""}
                        handleSubmit={(payment) => handleSubmitPayment(payment)}
                      />
                    </Show>
                  }
                >
                  <div class="flex flex-1 flex-col justify-center gap-4">
                    <div class="border-l-2 border-primary bg-primary/5 px-4 py-4">
                      <p class="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                        Total do pedido
                      </p>
                      <p class="mt-1 text-2xl font-bold text-primary">Gratuito</p>
                      <p class="mt-2 text-sm text-muted-foreground">
                        Conclua agora sem informar dados de pagamento.
                      </p>
                    </div>
                    <Button
                      type="button"
                      class="h-10 w-full"
                      disabled={props.submitting || ticketError()}
                      onClick={() => handleSubmitPayment()}
                    >
                      {props.submitting
                        ? "Confirmando…"
                        : "Finalizar pedido gratuito"}
                    </Button>
                  </div>
                </Show>
              </Show>
              <Button
                variant={paymentUnavailable() ? "outline" : "destructive"}
                class={
                  paymentUnavailable()
                    ? "mt-3 h-10 w-full"
                    : "mt-2 h-10 w-full bg-red-700 text-white hover:bg-red-800"
                }
                disabled={props.submitting}
                onClick={() =>
                  paymentUnavailable() ? returnToEvent() : setLeaveOpen(true)
                }
              >
                {paymentUnavailable() ? "Voltar ao evento" : "Cancelar compra"}
              </Button>
            </div>

            <Show when={!paymentUnavailable()}>
              <div class="grid grid-cols-2 gap-3 border-t border-border bg-muted/30 px-5 py-3 text-xs text-muted-foreground sm:px-6">
                <span class="flex items-center gap-2">
                  <Show
                    when={totalCents() === 0}
                    fallback={
                      <LucideShieldCheck class="size-4 shrink-0 text-primary" />
                    }
                  >
                    <LucideCheck class="size-4 shrink-0 text-primary" />
                  </Show>
                  {totalCents() === 0 ? "Sem cobrança" : "Pagamento protegido"}
                </span>
                <span class="flex items-center gap-2">
                  <LucideCheck class="size-4 shrink-0 text-primary" />
                  {totalCents() === 0
                    ? "Confirmação imediata"
                    : "Status em tempo real"}
                </span>
              </div>
            </Show>
          </section>
        </div>

        <AlertModal
          open={leaveOpen()}
          onOpenChange={setLeaveOpen}
          title="Cancelar checkout?"
          description="Seus itens permanecem no carrinho. Nenhum pagamento será iniciado ao sair desta tela."
          confirmLabel="Voltar ao evento"
          cancelLabel="Continuar compra"
          onConfirm={returnToEvent}
        />
      </div>
    </Show>
  );
}
