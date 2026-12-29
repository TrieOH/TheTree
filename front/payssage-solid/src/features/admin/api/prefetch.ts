import type { RouterSession } from "@trieoh/front-core-solid";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";
import { prefetchQuery, type QueryOptions } from "@/shared/lib/route-data";
import { selectedWallet, type WorkspaceSearch } from "../model/workspace";
import { walletsQueryOptions } from "./workspace";

type Context = { session?: RouterSession };

export const actorOf = (context: Context) =>
  context.session?.service.profile()?.id;

/** What a wallet page is about, for `loaderDeps`. */
export const walletDeps = (from: { search: WorkspaceSearch }) => ({
  org: from.search.org,
  wallet: from.search.wallet,
});

export function warm(queries: readonly QueryOptions[]) {
  for (const query of queries) void prefetchQuery(appQueryClient, query);
}

/**
 * Loader of a wallet page. It asks for the data while the page's code is still
 * on its way, as soon as someone points at the link, and the page never waits
 * for it: a click has to answer at once.
 */
export function walletLoader(
  queries: (
    actorId: string | undefined,
    wallet: Wallet,
    wallets: readonly Wallet[],
  ) => QueryOptions[],
) {
  return (from: { context: Context; deps: WorkspaceSearch }) => {
    const actorId = actorOf(from.context);
    void appQueryClient
      .query(walletsQueryOptions(actorId, from.deps.org))
      .then(
        (wallets) => {
          const wallet = selectedWallet(wallets, from.deps.wallet);
          if (wallet) warm(queries(actorId, wallet, wallets));
        },
        // The page shows it.
        () => undefined,
      );
  };
}
