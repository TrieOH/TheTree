import type { JSX } from "@solidjs/web";
import { Link } from "@tanstack/solid-router";
import { Match, Switch, type ParentProps } from "solid-js";
import { Button, buttonVariants, EmptyState, Skeleton } from "@trieoh/ui-solid";
import Wallet from "~icons/lucide/wallet";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";

export function WalletState(
  props: ParentProps<{
    /** What to do when there are no wallets, if not to go and see them. */
    action?: JSX.Element;
  }>,
) {
  const { wallets, search } = useConsoleWorkspace();
  return (
    <Switch fallback={props.children}>
      <Match when={wallets().isPending}>
        <div role="status" aria-label="Carregando carteiras…" class="late">
          <Skeleton class="h-44 w-full rounded-xl" />
        </div>
      </Match>
      <Match when={wallets().isError}>
        <EmptyState
          glow={false}
          title="Não foi possível carregar as carteiras"
          action={
            <Button variant="outline" onClick={() => void wallets().refetch()}>
              Tentar novamente
            </Button>
          }
        />
      </Match>
      <Match when={!wallets().data?.length}>
        <EmptyState
          glow={false}
          icon={<Wallet class="size-6 text-ink" />}
          title="Nenhuma carteira neste espaço"
          description="Os pagamentos, os vendedores e os webhooks ficam dentro de uma carteira."
          action={
            props.action ?? (
              <Link
                class={buttonVariants({ variant: "outline" })}
                to="/admin/wallets"
                search={search()}
              >
                Abrir carteiras
              </Link>
            )
          }
        />
      </Match>
    </Switch>
  );
}
