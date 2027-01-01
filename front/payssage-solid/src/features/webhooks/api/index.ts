import {
  useCreateWebhookEndpointForm,
  useUpdateWebhookEndpointForm,
  type Form,
} from "@gen/forms";
import {
  change,
  deleteWebhookEndpointMutation,
  getWebhookDeliveryQuery,
  getWebhookEventQuery,
  listWebhookDeliveriesQuery,
  listWebhookEndpointsQuery,
  listWebhookEventsQuery,
  resendWebhookDeliveryMutation,
  rotateWebhookSecretMutation,
  testWebhookEndpointMutation,
  updateWebhookEndpointMutation,
} from "@gen/queries";
import type {
  CreateWebhookEndpointRequest,
  UpdateWebhookEndpointRequest,
  Wallet,
  WebhookDelivery,
  WebhookDeliveryStatus,
  WebhookEndpoint,
} from "@trieoh/payssage-api/schemas";
import {
  useMutation,
  usePagedQuery,
  useQuery,
  useQueryClient,
} from "@trieoh/front-core-solid";
import { oldestFirst, put, without } from "@/shared/lib/cached-list";
import { auditLog, type Signal } from "@/shared/lib/queries";
import { LIVE, SOON } from "@/shared/lib/query-client";
import { checkEndpoints } from "../model/check-endpoints";
import { failingKeys } from "./query-keys";

const LIMIT = 15;

export function endpointsQuery(walletId: string) {
  const endpoints = listWebhookEndpointsQuery(walletId);
  return {
    ...endpoints,
    queryFn: async (context?: Signal) =>
      oldestFirst(await endpoints.queryFn(context)),
  };
}
export const useEndpoints = (wallet: Wallet) =>
  useQuery(() => endpointsQuery(wallet.id));
export const useEvents = (
  wallet: Wallet,
  eventType: () => string | undefined,
) =>
  usePagedQuery((cursor) => ({
    ...listWebhookEventsQuery(wallet.id, {
      event_type: eventType(),
      cursor,
      limit: LIMIT,
    }),
    staleTime: LIVE,
  }));
/**
 * When to look at deliveries again: soon while one is on its way, and now and
 * then while one waits for its next try, which takes from a minute to hours.
 */
function nextLook(deliveries: WebhookDelivery[] = []) {
  const waiting = deliveries.filter(({ status }) => status === "pending");
  if (!waiting.length) return false;
  return waiting.some(({ attempts }) => !attempts) ? SOON : 60_000;
}
export const useDeliveries = (
  endpointId: string,
  status: () => WebhookDeliveryStatus | undefined,
) =>
  usePagedQuery<WebhookDelivery>((cursor) => ({
    ...listWebhookDeliveriesQuery(endpointId, {
      status: status(),
      cursor,
      limit: LIMIT,
    }),
    staleTime: LIVE,
    refetchInterval: (query) => nextLook(query.state.data?.items),
  }));

/** One delivery as it is now, since the list may have brought it a while ago. */
export const useDelivery = (listed: WebhookDelivery) =>
  useQuery(() => ({
    ...getWebhookDeliveryQuery(listed.id),
    placeholderData: listed,
    staleTime: 0,
    refetchInterval: (query) =>
      nextLook(query.state.data && [query.state.data]),
  }));
export const useEvent = (id: string) =>
  useQuery(() => getWebhookEventQuery(id));

/** The endpoints that didn't get the last thing sent to them. */
export function useFailingEndpoints(wallet: Wallet) {
  const endpoints = useEndpoints(wallet);
  const active = () => endpoints().data?.filter((item) => !item.paused) ?? [];
  const checks = useQuery(() => {
    const targets = active();
    return {
      queryKey: failingKeys.of(targets.map((item) => item.id)),
      enabled: targets.length > 0,
      staleTime: 60_000,
      queryFn: (context: Signal) =>
        checkEndpoints(
          targets,
          async (endpoint) => {
            const last = listWebhookDeliveriesQuery(endpoint.id, { limit: 1 });
            const [delivery] = (await last.queryFn(context)).items;
            return delivery?.status === "failed";
          },
          context.signal,
        ),
    };
  });
  return () => ({
    data: checks().data?.failing ?? [],
    pending:
      endpoints().isPending || (active().length > 0 && checks().isPending),
    incomplete:
      endpoints().isError || checks().isError || !!checks().data?.incomplete,
  });
}

/** For what answers with the endpoint as it is now. */
const saved = (_: unknown, endpoint: WebhookEndpoint) => [
  change(endpointsQuery(endpoint.wallet_id), put(endpoint)),
];
/** Creates an endpoint, or changes the one it is given. */
export function useEndpointForm(
  wallet: Wallet,
  endpoint: WebhookEndpoint | undefined,
  onSaved: (id: string) => void,
) {
  const options = {
    refresh: auditLog,
    update: saved,
    onSuccess: ({ id }: WebhookEndpoint) => onSaved(id),
  };
  // Both have the fields the dialog shows.
  return endpoint
    ? (useUpdateWebhookEndpointForm(
        () => endpoint,
        options,
      ) as unknown as Form<CreateWebhookEndpointRequest>)
    : useCreateWebhookEndpointForm(() => ({ walletId: wallet.id }), options);
}
export function useChangeEndpoint(endpointId: string) {
  const { mutationFn } = updateWebhookEndpointMutation(useQueryClient(), {
    update: saved,
  });
  return useMutation({
    mutationFn: (data: UpdateWebhookEndpointRequest) =>
      mutationFn({ endpointId, data }),
  });
}
export function useRotateSecret(endpointId: string) {
  const { mutationFn } = rotateWebhookSecretMutation(useQueryClient(), {
    update: saved,
  });
  return useMutation({ mutationFn: () => mutationFn({ endpointId }) });
}
export function useDeleteEndpoint({ id, wallet_id }: WebhookEndpoint) {
  const { mutationFn } = deleteWebhookEndpointMutation(useQueryClient(), {
    update: () => [change(endpointsQuery(wallet_id), without(id))],
  });
  return useMutation({ mutationFn: () => mutationFn({ endpointId: id }) });
}

/** Something was sent, and only what tells about that is old now. */
const sentTo = (walletId: string, endpointId: string) => [
  listWebhookDeliveriesQuery(endpointId),
  listWebhookEventsQuery(walletId),
  { queryKey: failingKeys.all },
];
export function useTestEndpoint({ id, wallet_id }: WebhookEndpoint) {
  const { mutationFn } = testWebhookEndpointMutation(useQueryClient(), {
    refresh: sentTo(wallet_id, id),
  });
  return useMutation({ mutationFn: () => mutationFn({ endpointId: id }) });
}
export function useResend(
  wallet: Wallet,
  { id, endpoint_id }: WebhookDelivery,
) {
  const { mutationFn } = resendWebhookDeliveryMutation(useQueryClient(), {
    refresh: sentTo(wallet.id, endpoint_id),
    update: (_, delivery) => [
      change(getWebhookDeliveryQuery(delivery.id), () => delivery),
    ],
  });
  return useMutation({ mutationFn: () => mutationFn({ deliveryId: id }) });
}
