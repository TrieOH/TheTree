import {
  useCreateWebhookEndpointForm,
  useUpdateWebhookEndpointForm,
  type Form,
} from "@gen/forms";
import {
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
import { useMutation, usePagedQuery, useQuery } from "@trieoh/front-core-solid";
import { oldestFirst, put, without } from "@/shared/lib/cached-list";
import { auditLog, send } from "@/shared/lib/queries";
import { LIVE, SOON } from "@/shared/lib/query-client";
import { useCache } from "@/shared/lib/use-cache";
import { failingKeys } from "./query-keys";

const LIMIT = 15;

export function endpointsQuery(walletId: string) {
  const endpoints = listWebhookEndpointsQuery(walletId);
  return {
    ...endpoints,
    queryFn: async () => oldestFirst(await endpoints.queryFn()),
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
  return useQuery(() => ({
    queryKey: failingKeys.of(active().map((item) => item.id)),
    enabled: active().length > 0,
    staleTime: 60_000,
    queryFn: async () => {
      const failing = active().map(async (endpoint) => {
        const last = listWebhookDeliveriesQuery(endpoint.id, { limit: 1 });
        const [delivery] = (await last.queryFn()).items;
        return delivery?.status === "failed" ? [endpoint] : [];
      });
      return (await Promise.all(failing)).flat();
    },
  }));
}

/** The ones that answer with the endpoint as it is now. */
function useSaved<Input>(save: (input: Input) => Promise<WebhookEndpoint>) {
  const { edit } = useCache();
  return useMutation({
    mutationFn: save,
    onSuccess: (endpoint: WebhookEndpoint) =>
      edit(endpointsQuery(endpoint.wallet_id), put(endpoint)),
  });
}
/** Creates an endpoint, or changes the one it is given. */
export function useEndpointForm(
  wallet: Wallet,
  endpoint: WebhookEndpoint | undefined,
  onSaved: (id: string) => void,
) {
  const { edit } = useCache();
  const options = {
    refresh: auditLog,
    onSuccess: async (saved: WebhookEndpoint) => {
      await edit(endpointsQuery(saved.wallet_id), put(saved));
      onSaved(saved.id);
    },
  };
  // Both have the fields the dialog shows.
  return endpoint
    ? (useUpdateWebhookEndpointForm(
        () => endpoint,
        options,
      ) as unknown as Form<CreateWebhookEndpointRequest>)
    : useCreateWebhookEndpointForm(() => ({ walletId: wallet.id }), options);
}
export const useChangeEndpoint = (id: string) =>
  useSaved((input: UpdateWebhookEndpointRequest) =>
    send(updateWebhookEndpointMutation, { endpointId: id, data: input }),
  );
export const useRotateSecret = (id: string) =>
  useSaved<void>(() => send(rotateWebhookSecretMutation, { endpointId: id }));
export function useDeleteEndpoint({ id, wallet_id }: WebhookEndpoint) {
  const { edit } = useCache();
  return useMutation({
    mutationFn: () => send(deleteWebhookEndpointMutation, { endpointId: id }),
    onSuccess: () => edit(endpointsQuery(wallet_id), without(id)),
  });
}

/** Something was sent, and only what tells about that is old now. */
function useSend<Input>(
  walletId: string,
  sendIt: (input: Input) => Promise<WebhookDelivery>,
) {
  const { client, refresh } = useCache();
  return useMutation({
    mutationFn: sendIt,
    onSuccess: (delivery: WebhookDelivery) => {
      const { queryKey } = getWebhookDeliveryQuery(delivery.id);
      client.setQueryData(queryKey, delivery);
      return refresh(
        listWebhookDeliveriesQuery(delivery.endpoint_id),
        listWebhookEventsQuery(walletId),
        { queryKey: failingKeys.all },
      );
    },
  });
}
export const useTestEndpoint = ({ id, wallet_id }: WebhookEndpoint) =>
  useSend<void>(wallet_id, () =>
    send(testWebhookEndpointMutation, { endpointId: id }),
  );
export const useResend = (wallet: Wallet) =>
  useSend(wallet.id, (id: string) =>
    send(resendWebhookDeliveryMutation, { deliveryId: id }),
  );
