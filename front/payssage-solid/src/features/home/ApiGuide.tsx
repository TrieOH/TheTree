import { Button } from "@trieoh/ui-solid";
import { For } from "solid-js";
import Arrow from "~icons/lucide/arrow-up-right";
import { routes, operations, type Operation } from "./operations";
import Key from "~icons/lucide/key-round";
import Box from "~icons/lucide/box";
import Hook from "~icons/lucide/webhook";
const guideList = [
  {
    title: "Autenticação",
    description: "Configure a chave da carteira no servidor.",
    icon: Key,
    operation: routes.key,
  },
  {
    title: "Vendedores",
    description: "Conecte uma conta pelo login do provedor.",
    icon: Box,
    operation: routes.connectSeller,
  },
  {
    title: "Webhooks",
    description: "Registre o endereço que recebe os eventos.",
    icon: Hook,
    operation: routes.registerWebhook,
  },
];
export function ApiGuide(props: { onSelect: (op: Operation) => void }) {
  return (
    <>
      <section id="quickstart" class="py-10 md:py-16">
        <h2 class="mb-3 text-3xl font-medium tracking-tighter md:text-5xl">
          Guias de integração
        </h2>
        <p class="mb-8 text-muted-foreground">
          Para testar seu primeiro Pix, gere uma chave na carteira sandbox,
          conecte um vendedor e configure um webhook para receber a confirmação.
        </p>
        <div class="grid gap-6 md:grid-cols-3">
          <For each={guideList}>
            {(guide) => (
              <Button
                variant="ghost"
                class="group grid h-auto justify-start rounded-none px-0 whitespace-normal gap-3 hover:border-accent border-t border-border py-6 text-left"
                onClick={() => props.onSelect(guide.operation)}
              >
                <guide.icon class="size-6 text-accent" />
                <span class="flex items-center gap-1 group-hover:text-ink text-xl font-semibold">
                  {guide.title} <Arrow class="size-4" />
                </span>
                <span class="text-sm text-muted-foreground">
                  {guide.description}
                </span>
              </Button>
            )}
          </For>
        </div>
      </section>
      <section id="api" class="pb-16">
        <h2 class="mb-6 text-2xl font-semibold">Principais rotas da API</h2>
        <For each={operations}>
          {(op) => (
            <Button
              variant="ghost"
              class="flex h-auto w-full rounded-none px-0 whitespace-normal hover:text-ink flex-wrap items-center justify-between gap-2 border-t border-border py-4 text-left text-sm"
              onClick={() => props.onSelect(op)}
            >
              <code class="min-w-0 wrap-anywhere">
                <span class="text-ink">{op.method}</span> {op.path}
              </code>
              <span class="flex items-center gap-2 text-muted-foreground">
                {op.title}
                <Arrow />
              </span>
            </Button>
          )}
        </For>
      </section>
    </>
  );
}
