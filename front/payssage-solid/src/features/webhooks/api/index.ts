import {
  createWebhookEndpoint,
  deleteWebhookEndpoint,
  getWebhookDelivery,
  getWebhookEvent,
  listWebhookDeliveries,
  listWebhookEndpoints,
  listWebhookEvents,
  resendWebhookDelivery,
  rotateWebhookSecret,
  testWebhookEndpoint,
  updateWebhookEndpoint,
} from "@trieoh/payssage-api";
import type {
  CreateWebhookEndpointRequest,
  UpdateWebhookEndpointRequest,
  Wallet,
  WebhookDelivery,
  WebhookDeliveryStatus,
  WebhookEndpoint,
} from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useMutation, useQuery } from "@trieoh/front-core-solid";
import { dataOf, done, itemsOf, type Signal } from "@/shared/lib/api-response";
import { oldestFirst, put, without } from "@/shared/lib/cached-list";
import { usePagedQuery } from "@/shared/lib/paged-query";
import { LIVE, SOON } from "@/shared/lib/query-client";
import { webhookKeys } from "@/shared/lib/query-keys";
import { useCache } from "@/shared/lib/use-cache";

const LIMIT = 15;

export const endpointsQuery = (
  actorId: string | undefined,
  wallet: Wallet,
) => ({
  queryKey: webhookKeys.list(actorId, wallet.id, "endpoints"),
  queryFn: async ({ signal }: Signal) =>
    oldestFirst(await itemsOf(listWebhookEndpoints(wallet.id, { signal }))),
});
export function eventsQuery(
  actorId: string | undefined,
  wallet: Wallet,
  eventType?: string,
  cursor?: string,
) {
  const params = { event_type: eventType, cursor, limit: LIMIT };
  return {
    queryKey: webhookKeys.list(actorId, wallet.id, "events", params),
    staleTime: LIVE,
    queryFn: ({ signal }: Signal) =>
      dataOf(listWebhookEvents(wallet.id, params, { signal })),
  };
}

export function useEndpoints(wallet: Wallet) {
  const { auth } = useAuth();
  return useQuery(() => endpointsQuery(auth.profile()?.id, wallet));
}
export function useEvents(wallet: Wallet, eventType: () => string | undefined) {
  const { auth } = useAuth();
  return usePagedQuery((cursor) =>
    eventsQuery(auth.profile()?.id, wallet, eventType(), cursor),
  );
}
/**
 * When to look at deliveries again: soon while one is on its way, and now and
 * then while one waits for its next try, which takes from a minute to hours.
 */
function nextLook(deliveries: WebhookDelivery[] = []) {
  const waiting = deliveries.filter(({ status }) => status === "pending");
  if (!waiting.length) return false;
  return waiting.some(({ attempts }) => !attempts) ? SOON : 60_000;
}
export function useDeliveries(
  wallet: Wallet,
  endpointId: string,
  status: () => WebhookDeliveryStatus | undefined,
) {
  const { auth } = useAuth();
  return usePagedQuery<WebhookDelivery>((cursor) => {
    const params = { status: status(), cursor, limit: LIMIT };
    return {
      queryKey: webhookKeys.list(
        auth.profile()?.id,
        wallet.id,
        "deliveries",
        endpointId,
        params,
      ),
      staleTime: LIVE,
      refetchInterval: (query) => nextLook(query.state.data?.items),
      queryFn: ({ signal }: Signal) =>
        dataOf(listWebhookDeliveries(endpointId, params, { signal })),
    };
  });
}

/** One delivery as it is now, since the list may have brought it a while ago. */
export function useDelivery(wallet: Wallet, listed: WebhookDelivery) {
  const { auth } = useAuth();
  return useQuery(() => ({
    queryKey: webhookKeys.list(
      auth.profile()?.id,
      wallet.id,
      "delivery",
      listed.id,
    ),
    placeholderData: listed,
    staleTime: 0,
    refetchInterval: (query) =>
      nextLook(query.state.data && [query.state.data]),
    queryFn: ({ signal }: Signal): Promise<WebhookDelivery> =>
      dataOf(getWebhookDelivery(listed.id, { signal })),
  }));
}
export function useEvent(wallet: Wallet, id: string) {
  const { auth } = useAuth();
  return useQuery(() => ({
    queryKey: webhookKeys.list(auth.profile()?.id, wallet.id, "event", id),
    queryFn: ({ signal }: Signal) => dataOf(getWebhookEvent(id, { signal })),
  }));
}

/** The endpoints that didn't get the last thing sent to them. */
export function useFailingEndpoints(wallet: Wallet) {
  const { auth } = useAuth();
  const endpoints = useEndpoints(wallet);
  const active = () => endpoints().data?.filter((item) => !item.paused) ?? [];
  return useQuery(() => ({
    queryKey: webhookKeys.list(
      auth.profile()?.id,
      wallet.id,
      "failing",
      active().map((item) => item.id),
    ),
    enabled: active().length > 0,
    staleTime: 60_000,
    queryFn: async ({ signal }: Signal) => {
      const failing = active().map(async (endpoint) => {
        const [last] = await itemsOf(
          listWebhookDeliveries(endpoint.id, { limit: 1 }, { signal }),
        );
        return last?.status === "failed" ? [endpoint] : [];
      });
      return (await Promise.all(failing)).flat();
    },
  }));
}

/** The four that answer with the endpoint as it is now. */
function useSaved<Input>(save: (input: Input) => Promise<WebhookEndpoint>) {
  const { actorId, edit } = useCache();
  return useMutation({
    mutationFn: save,
    onSuccess: (endpoint: WebhookEndpoint) =>
      edit(
        webhookKeys.list(actorId(), endpoint.wallet_id, "endpoints"),
        put(endpoint),
      ),
  });
}
export const useCreateEndpoint = (wallet: Wallet) =>
  useSaved((input: CreateWebhookEndpointRequest) =>
    dataOf(createWebhookEndpoint(wallet.id, input)),
  );
export const useChangeEndpoint = (id: string) =>
  useSaved((input: UpdateWebhookEndpointRequest) =>
    dataOf(updateWebhookEndpoint(id, input)),
  );
export const useRotateSecret = (id: string) =>
  useSaved<void>(() => dataOf(rotateWebhookSecret(id)));
export function useDeleteEndpoint({ id, wallet_id }: WebhookEndpoint) {
  const { actorId, edit } = useCache();
  return useMutation({
    mutationFn: () => done(deleteWebhookEndpoint(id)),
    onSuccess: () =>
      edit(
        webhookKeys.list(actorId(), wallet_id, "endpoints"),
        without<WebhookEndpoint>(id),
      ),
  });
}

/** Something was sent, and only what tells about that is old now. */
function useSend<Input>(
  walletId: string,
  send: (input: Input) => Promise<WebhookDelivery>,
) {
  const { client, actorId, refresh } = useCache();
  const about = (...rest: unknown[]) =>
    webhookKeys.list(actorId(), walletId, ...rest);
  return useMutation({
    mutationFn: send,
    onSuccess: (delivery: WebhookDelivery) => {
      client.setQueryData(about("delivery", delivery.id), delivery);
      return refresh(
        about("deliveries", delivery.endpoint_id),
        about("events"),
        about("failing"),
      );
    },
  });
}
export const useTestEndpoint = ({ id, wallet_id }: WebhookEndpoint) =>
  useSend<void>(wallet_id, () => dataOf(testWebhookEndpoint(id)));
export const useResend = (wallet: Wallet) =>
  useSend(wallet.id, (id: string) => dataOf(resendWebhookDelivery(id)));
