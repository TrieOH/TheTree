import { createQueryClient } from "@trieoh/front-core-solid";
import { auditLog } from "./queries";

/** One cache for the pages and for the routes that load ahead of them. */
export const appQueryClient = createQueryClient();

if (typeof window !== "undefined") {
  // Coming back to the tab, or online again, asks for what got old meanwhile:
  // people leave to pay, to answer a dispute or to connect a seller.
  appQueryClient.mount();
  // Whatever is done in the console goes to the audit log.
  appQueryClient.getMutationCache().subscribe((event) => {
    if (event.type === "updated" && event.action.type === "success")
      for (const { queryKey } of auditLog)
        void appQueryClient.invalidateQueries({ queryKey });
  });
}

/**
 * How long to trust what changes without anyone doing it here: payments come
 * in, sellers connect and people answer. The rest is good for 5 minutes, since
 * what is changed here is also changed in the cache.
 */
export const LIVE = 30_000;
/** How often to look again at something that is about to change. */
export const SOON = 5_000;
