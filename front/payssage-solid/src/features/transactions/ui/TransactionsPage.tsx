import { useNavigate, useSearch } from "@tanstack/solid-router";
import { Tabs } from "@trieoh/ui-solid";
import { createMemo, Show } from "solid-js";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { AdminPage } from "@/features/admin/shell/AdminPage";
import { CurrentWallet } from "@/features/admin/shell/WalletPage";
import { WalletState } from "@/features/admin/shell/WalletState";
import { Environment } from "@/features/wallets/ui/Environment";
import { everyWallet } from "../model/search";
import { Transactions } from "./Transactions";

/** The payments of the wallet in the header, or of all of them together. */
export function TransactionsPage() {
  const workspace = useConsoleWorkspace();
  const search = useSearch({ from: "/admin/transactions" });
  const navigate = useNavigate({ from: "/admin/transactions" });
  const wallets = () => workspace.wallets().data ?? [];
  const every = () => search().view === "all";
  const showTabs = createMemo(() => wallets().length > 1 || every());
  // What is asked for depends on these, and not on the wallets being read again.
  const source = createMemo(
    () => everyWallet(wallets(), search().org, search().test),
    {
      equals: (a, b) =>
        a.sandbox === b.sandbox && a.every?.org === b.every?.org,
    },
  );
  return (
    <AdminPage
      title="Transações"
      description="Pagamentos, devoluções e estornos registrados na carteira."
      badge={
        <Show when={every() ? source().sandbox : workspace.wallet()?.sandbox}>
          <Environment sandbox />
        </Show>
      }
      tabs={
        showTabs() ? (
          <Tabs
            ariaLabel="De quais carteiras"
            items={[
              { id: "wallet", label: "Esta carteira" },
              {
                id: "all",
                label: "Todas as carteiras",
                count: wallets().length || undefined,
              },
            ]}
            value={every() ? "all" : "wallet"}
            onChange={(next) => {
              // The sellers and groups of one wallet are not in the others.
              const { org, wallet, period, from, to, method } = search();
              void navigate({
                to: ".",
                search: {
                  org,
                  wallet,
                  period,
                  from,
                  to,
                  method,
                  view: next === "all" ? next : undefined,
                },
                replace: true,
                resetScroll: false,
              });
            }}
          />
        ) : undefined
      }
    >
      <Show
        when={every()}
        fallback={
          <CurrentWallet>
            {(wallet) => <Transactions source={wallet} wallets={[wallet]} />}
          </CurrentWallet>
        }
      >
        <WalletState>
          <Show when={source()} keyed>
            {(all) => <Transactions source={all} wallets={wallets()} />}
          </Show>
        </WalletState>
      </Show>
    </AdminPage>
  );
}
