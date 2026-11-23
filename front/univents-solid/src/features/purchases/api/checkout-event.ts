import type { QueryClient } from "@tanstack/query-core";
import { allPublicEventsQueryOptions } from "@/features/events/api";
import { allPublicEditionsQueryOptions } from "@/features/editions/api";
import { appSessionStorage } from "@/shared/lib/browser-storage";
import { degradeTo } from "@/shared/lib/degrade";

export type CheckoutEvent = {
  slug: string;
  name: string;
  editionId: string;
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
    if (
      saved?.editionId === editionId &&
      typeof saved.slug === "string" &&
      typeof saved.name === "string"
    )
      return saved;
    const events = await client.fetchQuery(allPublicEventsQueryOptions());
    for (const event of events) {
      const editions = await degradeTo(
        client.fetchQuery(allPublicEditionsQueryOptions(event.id)),
        [],
      );
      if (editions.some((edition) => edition.id === editionId)) {
        return {
          slug: event.slug,
          name: event.full_name,
          editionId,
          contactEmail: event.contact_email ?? undefined,
        };
      }
    }
    return null;
  },
});
