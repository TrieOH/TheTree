import type { JSX } from "@solidjs/web";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { EmptyState } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { Environment } from "@/features/wallets/ui/Environment";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";
import { AdminPage } from "./AdminPage";
import { WalletState } from "./WalletState";

/** Something about the wallet in the header. It starts over when that changes. */
export function CurrentWallet(props: {
  children: (wallet: Wallet) => JSX.Element;
}) {
  const { wallet } = useConsoleWorkspace();
  return (
    <WalletState>
      <Show
        when={wallet()}
        keyed
        fallback={
          <EmptyState
            glow={false}
            title="Carteira indisponível"
            description="Selecione outra carteira no menu acima."
          />
        }
      >
        {(current) => props.children(current)}
      </Show>
    </WalletState>
  );
}

/** A page about that wallet. */
export function WalletPage(props: {
  title: string;
  description?: string;
  tabs?: JSX.Element;
  children: (wallet: Wallet) => JSX.Element;
}) {
  const { wallet } = useConsoleWorkspace();
  return (
    <AdminPage
      title={props.title}
      description={props.description}
      tabs={props.tabs}
      badge={
        <Show when={wallet()?.sandbox}>
          <Environment sandbox />
        </Show>
      }
    >
      <CurrentWallet>{(current) => props.children(current)}</CurrentWallet>
    </AdminPage>
  );
}
