import type {
  Product,
  ProductVariant,
  StoreStockItem,
} from "@trieoh/univents-api/schemas";
import { For, Show, createMemo } from "solid-js";
import { Link } from "@tanstack/solid-router";
import ArrowRightIcon from "~icons/lucide/arrow-right";
import type { JSX } from "@solidjs/web";
import { buttonVariants } from "@trieoh/ui-solid";

const ArrowRight = ArrowRightIcon as unknown as () => JSX.Element;

import { ProductCard } from "./ProductCard";

export function ProductsSection(props: {
  products: { product: Product; variants: ProductVariant[] }[];
  stock: StoreStockItem[];
  eventSlug: string;
  editionId: string;
}) {
  const products = createMemo(() =>
    props.products.filter(({ variants }) => variants.length > 0),
  );
  const stock = createMemo(
    () => new Map(props.stock.map((item) => [item.id, item.stock])),
  );

  return (
    <Show when={products().length > 0}>
      <section class="w-full py-8">
        <div class="mb-6 text-center">
          <h2 class="text-2xl font-semibold tracking-tight text-foreground sm:text-3xl">
            Produtos
          </h2>
          <p class="mx-auto mt-2 max-w-xl text-sm leading-relaxed text-muted-foreground">
            Itens exclusivos disponíveis para esta edição do evento.
          </p>
        </div>
        <div class="mx-auto flex max-w-6xl flex-wrap justify-start gap-5">
          <For each={products().slice(0, 3)}>
            {({ product, variants }) => (
              <ProductCard
                product={product}
                variants={variants}
                stock={stock()}
                editionId={props.editionId}
              />
            )}
          </For>
        </div>
        <div class="mt-6 text-center">
          <Link
            class={buttonVariants({ variant: "ghost", size: "sm" })}
            to="/events/$slug/store"
            params={{ slug: props.eventSlug }}
            search={{ tab: "products", edition: props.editionId }}
          >
            Ver todos os produtos
            <ArrowRight />
          </Link>
        </div>
      </section>
    </Show>
  );
}
