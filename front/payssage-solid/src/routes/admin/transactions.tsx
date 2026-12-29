import { createFileRoute } from "@tanstack/solid-router";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { reportQuery, transactionsQuery } from "@/features/transactions/api";
import {
  everyWallet,
  readScope,
  transactionSearch,
} from "@/features/transactions/model/search";
import { TransactionsPage } from "@/features/transactions/ui/TransactionsPage";

export const Route = createFileRoute("/admin/transactions")({
  validateSearch: transactionSearch,
  loaderDeps: walletDeps,
  loader: ({ deps, location }) => {
    const search = transactionSearch.parse(location.search);
    const scope = readScope(search);
    return walletLoader((wallet, wallets) => {
      const source =
        search.view === "all"
          ? everyWallet(wallets, deps.org, search.test)
          : wallet;
      return [reportQuery(source, scope), transactionsQuery(source, scope)];
    })({ deps });
  },
  component: TransactionsPage,
});
