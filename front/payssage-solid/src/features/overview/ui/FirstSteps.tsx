import { Link } from "@tanstack/solid-router";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { buttonVariants, cn } from "@trieoh/ui-solid";
import { For, Show, type ParentProps } from "solid-js";
import Check from "~icons/lucide/check";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { useKeys } from "@/features/keys/api";
import { useSellers } from "@/features/sellers/api";
import { useEndpoints } from "@/features/webhooks/api";

/**
 * What a wallet needs before it can charge, in order. Once it has all of it, or
 * for who can't do any of it, `children` shows instead.
 */
export function FirstSteps(props: ParentProps<{ wallet: Wallet }>) {
  const { may, search } = useConsoleWorkspace();
  const sellers = useSellers(props.wallet);
  const keys = useKeys(props.wallet);
  const endpoints = useEndpoints(props.wallet);
  const steps = [
    {
      to: "/admin/sellers",
      title: "Conecte um vendedor",
      description: "É a conta do provedor que recebe o dinheiro.",
      action: "Conectar",
      done: () => Boolean(sellers().data?.some((seller) => seller.connected)),
    },
    {
      to: "/admin/keys",
      title: "Crie uma chave",
      description: "Com ela, o seu servidor cria os pagamentos.",
      action: "Criar chave",
      done: () => Boolean(keys().data?.some((key) => !key.revoked_at)),
    },
    {
      to: "/admin/webhooks",
      title: "Cadastre um webhook",
      description: "O seu app fica sabendo na hora quando alguém paga.",
      action: "Cadastrar",
      done: () => Boolean(endpoints().data?.length),
    },
  ] as const;
  const known = () =>
    [sellers(), keys(), endpoints()].every((query) => query.isSuccess);
  const next = () => steps.findIndex((step) => !step.done());
  return (
    <Show
      when={may("admin") && known() && next() >= 0}
      fallback={props.children}
    >
      <section
        aria-label="Primeiros passos"
        class="rounded-xl border border-border bg-card"
      >
        <header class="border-b border-border px-4 py-4 sm:px-6">
          <h2 class="font-heading text-lg font-semibold tracking-tight">
            Prepare a carteira para o primeiro pagamento
          </h2>
          <p class="mt-1 text-[13px] text-muted-foreground">
            {props.wallet.sandbox
              ? "A carteira está em sandbox, então dá para testar tudo sem mover dinheiro."
              : "A carteira está em produção. Para testar antes, mude para sandbox em Configurações."}
          </p>
        </header>
        <ol class="divide-y divide-border">
          <For each={steps}>
            {(step, index) => (
              <li class="flex items-center gap-3.5 px-4 py-3.5 text-sm sm:px-6">
                <span
                  class={cn(
                    "grid size-7 shrink-0 place-items-center rounded-full text-xs font-semibold",
                    step.done()
                      ? "bg-success/15 text-success"
                      : index() === next()
                        ? "bg-accent text-accent-foreground"
                        : "bg-muted text-muted-foreground",
                  )}
                >
                  <Show when={step.done()} fallback={index() + 1}>
                    <Check class="size-3.5" aria-label="Pronto" />
                  </Show>
                </span>
                <div class="min-w-0 flex-1">
                  <p
                    class={cn(
                      "font-medium",
                      step.done() && "text-muted-foreground",
                    )}
                  >
                    {step.title}
                  </p>
                  <p class="text-[13px] text-muted-foreground">
                    {step.description}
                  </p>
                </div>
                <Show when={!step.done()}>
                  <Link
                    to={step.to}
                    search={{ org: search().org, wallet: props.wallet.id }}
                    class={buttonVariants({
                      variant: index() === next() ? "default" : "outline",
                      size: "sm",
                    })}
                  >
                    {step.action}
                  </Link>
                </Show>
              </li>
            )}
          </For>
        </ol>
      </section>
    </Show>
  );
}
