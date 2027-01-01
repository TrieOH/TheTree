import { listWebhookDeliveriesQuery } from "@gen/queries";

/** The endpoints that are failing, found with one request to each. */
export const failingKeys = {
  all: [...listWebhookDeliveriesQuery.queryKey, "failing"] as const,
  of: (endpointIds: readonly string[]) =>
    [...failingKeys.all, endpointIds] as const,
};
