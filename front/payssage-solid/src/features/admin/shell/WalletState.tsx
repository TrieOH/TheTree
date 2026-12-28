import { Match, Switch, type ParentProps } from "solid-js";
import { Button, EmptyState, Loading } from "@trieoh/ui-solid";
import Wallet from "~icons/lucide/wallet";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";

export function WalletState(props: ParentProps) {
  const { wallets } = useConsoleWorkspace();
  return (
    <Switch fallback={props.children}>
      <Match when={wallets().isPending}>
        <Loading label="Carregando carteiras…" />
      </Match>
      <Match when={wallets().isError}>
        <EmptyState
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
          icon={<Wallet />}
          title="Nenhuma carteira neste espaço"
          description="As carteiras vinculadas a esta conta ou organização aparecerão aqui."
        />
      </Match>
    </Switch>
  );
}
