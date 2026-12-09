import { Button, EmptyState, buttonVariants } from "@trieoh/ui-solid";
import { For, Show, createSignal, untrack } from "solid-js";
import { Portal } from "@solidjs/web";
import type { JSX } from "@solidjs/web";
import MinusIcon from "~icons/lucide/minus";
import PlusIcon from "~icons/lucide/plus";
import ShoppingCartIcon from "~icons/lucide/shopping-cart";
import TrashIcon from "~icons/lucide/trash-2";
import XIcon from "~icons/lucide/x";
import { useCart } from "../hooks/use-cart";
import { Link } from "@tanstack/solid-router";

const Minus = MinusIcon as unknown as () => JSX.Element;
const Plus = PlusIcon as unknown as () => JSX.Element;
const ShoppingCart = ShoppingCartIcon as unknown as () => JSX.Element;
const Trash = TrashIcon as unknown as () => JSX.Element;
const X = XIcon as unknown as () => JSX.Element;
const money = (cents: number) =>
  new Intl.NumberFormat("pt-BR", {
    style: "currency",
    currency: "BRL",
  }).format(cents / 100);

export function EventCart(props: { editionId: string; eventSlug: string }) {
  const [open, setOpen] = createSignal(false);
  const editionId = untrack(() => props.editionId);
  const cart = useCart(editionId);

  return (
    <>
      <Portal>
        <div
          class={`fixed inset-0 z-50 ${open() ? "visible" : "invisible pointer-events-none"}`}
        >
          <Button
            variant="ghost"
            size="icon"
            shape="sharp"
            aria-label="Fechar carrinho"
            class={`absolute inset-0 size-full bg-black/30 backdrop-blur-sm transition-opacity hover:bg-black/30 ${open() ? "opacity-100" : "opacity-0"}`}
            onClick={() => setOpen(false)}
          />
          <aside
            role="dialog"
            aria-modal="true"
            aria-label="Seu carrinho"
            class={`absolute bottom-0 right-0 top-0 flex w-full max-w-100 flex-col border-l border-border bg-background shadow-2xl transition-transform duration-300 ${open() ? "translate-x-0" : "translate-x-full"}`}
          >
            <header class="flex items-center justify-between border-b border-border bg-card px-5 py-4">
              <div class="flex items-center gap-3">
                <span class="size-5 text-primary">
                  <ShoppingCart />
                </span>
                <h2 class="text-sm font-semibold uppercase tracking-wide">
                  Seu Carrinho
                </h2>
              </div>
              <Button
                variant="ghost"
                size="icon"
                aria-label="Fechar carrinho"
                class="size-8 [&>svg]:size-4"
                onClick={() => setOpen(false)}
              >
                <X />
              </Button>
            </header>
            <div class="flex-1 overflow-y-auto">
              <Show
                when={cart.items().length > 0}
                fallback={
                  <div class="grid h-full place-items-center px-5">
                    <EmptyState
                      variant="plain"
                      glow={false}
                      icon={
                        <span class="size-6">
                          <ShoppingCart />
                        </span>
                      }
                      title="Carrinho vazio"
                      description="Adicione um ingresso ou produto para começar."
                    />
                  </div>
                }
              >
                <For each={cart.items()}>
                  {(item) => (
                    <div class="flex gap-3 border-b border-border/60 bg-card p-4">
                      <div class="min-w-0 flex-1">
                        <p class="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
                          {item.type === "ticket" ? "Ingresso" : "Produto"}
                        </p>
                        <h3 class="truncate text-sm font-medium">
                          {item.name}
                        </h3>
                        <p class="mt-0.5 text-xs text-muted-foreground">
                          {money(item.price_cents)} un
                        </p>
                        <div class="mt-3 flex items-center gap-1.5">
                          <Button
                            variant="outline"
                            size="icon"
                            aria-label="Diminuir quantidade"
                            class="size-8 [&>svg]:size-4"
                            disabled={item.quantity <= 1}
                            onClick={() =>
                              cart.quantity(item, item.quantity - 1)
                            }
                          >
                            <Minus />
                          </Button>
                          <span class="flex h-8 min-w-8 items-center justify-center text-sm font-semibold tabular-nums">
                            {item.quantity}
                          </span>
                          <Button
                            variant="outline"
                            size="icon"
                            aria-label="Aumentar quantidade"
                            class="size-8 [&>svg]:size-4"
                            disabled={
                              item.type === "ticket" ||
                              item.quantity >= (item.stock ?? 999)
                            }
                            onClick={() =>
                              cart.quantity(item, item.quantity + 1)
                            }
                          >
                            <Plus />
                          </Button>
                        </div>
                      </div>
                      <div class="flex flex-col items-end justify-between">
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label="Remover item"
                          class="size-8 text-muted-foreground hover:text-destructive [&>svg]:size-4"
                          onClick={() => cart.remove(item)}
                        >
                          <Trash />
                        </Button>
                        <strong class="text-sm">
                          {money(item.price_cents * item.quantity)}
                        </strong>
                      </div>
                    </div>
                  )}
                </For>
              </Show>
            </div>
            <Show when={cart.items().length > 0}>
              <footer class="border-t border-border bg-card p-5">
                <div class="mb-4 flex items-center justify-between">
                  <span class="text-sm font-semibold uppercase">Total</span>
                  <strong class="text-2xl text-primary">
                    {money(cart.total())}
                  </strong>
                </div>
                <Show when={props.eventSlug}>
                  {(slug) => (
                    <Link
                      to="/events/$slug/checkout"
                      params={{ slug: slug() }}
                      search={{ edition: props.editionId }}
                      class={buttonVariants({ size: "lg", class: "w-full" })}
                    >
                      Comprar
                    </Link>
                  )}
                </Show>
                <Button
                  type="button"
                  variant="outline"
                  class="mt-2 w-full"
                  onClick={() => cart.clear()}
                >
                  Limpar carrinho
                </Button>
              </footer>
            </Show>
          </aside>
        </div>
      </Portal>
      <Button
        type="button"
        aria-label="Abrir carrinho"
        shape="pill"
        class="fixed bottom-24 right-4 z-40 h-13 px-5 shadow-md md:right-8"
        onClick={() => setOpen(true)}
      >
        <span class="size-5">
          <ShoppingCart />
        </span>
        <span class="hidden sm:inline">Carrinho</span>
        <Show when={cart.count() > 0}>
          <span class="ml-2 rounded-full bg-background px-2 py-0.5 text-xs font-bold text-foreground">
            {cart.count()}
          </span>
        </Show>
      </Button>
    </>
  );
}
