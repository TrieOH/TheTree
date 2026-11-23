import type { QueryClient } from "@tanstack/query-core";
import { allPublicEventsQueryOptions } from "@/features/events/api";
import { allPublicEditionsQueryOptions } from "@/features/editions/api";
import { appSessionStorage } from "@/shared/lib/browser-storage";
import { degradeTo } from "@/shared/lib/degrade";

export type CheckoutEvent = {
  slug: string;
  name: string;
  editionId: string;
  editionName?: string;
  contactEmail?: string;
};

/** Reuses the purchase's event context; direct links resolve through public caches. */
export const checkoutEventQueryOptions = (editionId: string) => ({
  queryKey: ["purchases", "event", editionId],
  queryFn: async ({
    client,
  }: {
    client: QueryClient;
  }): Promise<CheckoutEvent | null> => {
    const saved = appSessionStorage.getJson<CheckoutEvent | null>(
      `purchase-event:${editionId}`,
      null,
    );
    const cached =
      saved?.editionId === editionId &&
      typeof saved.slug === "string" &&
      typeof saved.name === "string"
        ? saved
        : null;
    if (cached?.editionName) return cached;
    const events = await degradeTo(
      client.fetchQuery(allPublicEventsQueryOptions()),
      [],
    );
    for (const event of events) {
      const editions = await degradeTo(
        client.fetchQuery(allPublicEditionsQueryOptions(event.id)),
        [],
      );
      const edition = editions.find((item) => item.id === editionId);
      if (edition) {
        return {
          slug: event.slug,
          name: event.full_name,
          editionId,
          editionName: edition.name,
          contactEmail: event.contact_email ?? undefined,
        };
      }
    }
    return cached;
  },
});
