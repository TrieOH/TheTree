import { useQueryClient } from "@trieoh/front-core-solid";
import type { StoreStockItem } from "@trieoh/univents-api/schemas";
import { createEffect, createSignal, type Accessor } from "solid-js";
import { Data, Effect, Fiber, Predicate, Schedule, Schema } from "effect";
import { productKeys } from "../api/query-keys";
import { cart } from "../model/cart";

export class InventoryStreamConnectionError extends Data.TaggedError(
  "InventoryStreamConnectionError",
)<{
  readonly message?: string;
  readonly cause?: unknown;
}> { }

export class InventoryStreamParseError extends Data.TaggedError(
  "InventoryStreamParseError",
)<{
  readonly rawData: string;
  readonly eventType: "snapshot" | "stock";
  readonly cause: unknown;
}> { }

export const isValidStoreStockItem = Schema.is(Schema.Struct({
  id: Schema.NonEmptyString,
  item_type: Schema.Literals(["ticket", "product", "program_occurrence"]),
  stock: Schema.NullOr(Schema.Int),
}));

// Reservations may exceed a newly lowered capacity.
function availableStock(item: StoreStockItem): StoreStockItem {
  return item.stock !== null && item.stock < 0 ? { ...item, stock: 0 } : item;
}

export const parseSnapshotData = (
  rawData: string,
): Effect.Effect<StoreStockItem[], InventoryStreamParseError> =>
  Effect.try({
    try: () => {
      const parsed = JSON.parse(rawData);
      if (!Array.isArray(parsed)) throw new Error("Lista de estoque inválida.");
      return parsed.filter(isValidStoreStockItem).map(availableStock);
    },
    catch: (cause) =>
      new InventoryStreamParseError({
        rawData,
        eventType: "snapshot",
        cause,
      }),
  });

export const parseStockData = (
  rawData: string,
): Effect.Effect<StoreStockItem, InventoryStreamParseError> =>
  Effect.try({
    try: () => {
      const parsed = JSON.parse(rawData);
      if (!isValidStoreStockItem(parsed)) {
        throw new Error("Item de estoque inválido.");
      }
      return availableStock(parsed);
    },
    catch: (cause) =>
      new InventoryStreamParseError({
        rawData,
        eventType: "stock",
        cause,
      }),
  });

export interface InventoryStreamSessionParams {
  readonly editionId: string;
  readonly onSnapshot: (items: StoreStockItem[]) => void;
  readonly onStockUpdate: (item: StoreStockItem) => void;
  readonly onConnectionChange?: (connected: boolean) => void;
  readonly retrySchedule?: Schedule.Schedule<unknown, unknown>;
  readonly apiBaseUrl?: string;
  readonly EventSourceClass?: typeof EventSource;
}

export const defaultInventoryStreamRetrySchedule = Schedule.exponential("500 millis").pipe(
  Schedule.jittered,
  Schedule.upTo({ times: 10 }),
);

const safeCloseEventSource = (stream: EventSource) => {
  try {
    stream.close();
  } catch {
    // Socket was already closed or disposed
  }
};

export const inventoryStreamSessionEffect = (
  params: InventoryStreamSessionParams,
): Effect.Effect<void, unknown> =>
  Effect.gen(function* () {
    const singleAttempt = Effect.scoped(
      Effect.gen(function* () {
        const baseUrl =
          params.apiBaseUrl ??
          import.meta.env.VITE_API_URL ??
          "http://localhost:8081";
        const url = new URL(`/editions/${params.editionId}/store/stream`, baseUrl);

        const ES = params.EventSourceClass ?? globalThis.EventSource;
        if (!ES) {
          return;
        }

        const stream = yield* Effect.acquireRelease(
          Effect.sync(() => new ES(url)),
          (es) =>
            Effect.sync(() => {
              safeCloseEventSource(es);
              params.onConnectionChange?.(false);
            }),
        );

        yield* Effect.callback<void, InventoryStreamConnectionError>((resume, signal) => {
          stream.onopen = () => {
            params.onConnectionChange?.(true);
          };

          const handleSnapshot = (event: MessageEvent<string>) => {
            Effect.runSync(
              parseSnapshotData(String(event.data)).pipe(
                Effect.tap((items) =>
                  Effect.sync(() => params.onSnapshot(items)),
                ),
                Effect.orElseSucceed(() => []),
              ),
            );
          };

          const handleStock = (event: MessageEvent<string>) => {
            Effect.runSync(
              parseStockData(String(event.data)).pipe(
                Effect.tap((item) =>
                  Effect.sync(() => params.onStockUpdate(item)),
                ),
                Effect.orElseSucceed(() => null),
              ),
            );
          };

          stream.addEventListener("snapshot", handleSnapshot as EventListener);
          stream.addEventListener("stock", handleStock as EventListener);

          stream.onerror = (err) => {
            params.onConnectionChange?.(false);
            resume(
              Effect.fail(
                new InventoryStreamConnectionError({
                  message: "Erro na conexão SSE do inventário.",
                  cause: err,
                }),
              ),
            );
          };

          signal.addEventListener("abort", () => {
            safeCloseEventSource(stream);
          });
        });
      }),
    );

    const schedule =
      params.retrySchedule ?? defaultInventoryStreamRetrySchedule;

    yield* Effect.retry(singleAttempt, {
      schedule,
      while: Predicate.isTagged("InventoryStreamConnectionError"),
    });
  });

export interface UseInventoryStreamOptions {
  readonly onCartReduced?: () => void;
  readonly onConnectionChange?: (connected: boolean) => void;
  readonly retrySchedule?: Schedule.Schedule<unknown, unknown>;
  readonly apiBaseUrl?: string;
  readonly EventSourceClass?: typeof EventSource;
}

export function useInventoryStream(
  editionId: string | (() => string),
  initialStock: StoreStockItem[],
  options?: UseInventoryStreamOptions,
): Accessor<StoreStockItem[]> {
  const queryClient = useQueryClient();
  const [stockItems, setStockItems] = createSignal<StoreStockItem[]>(initialStock);

  const resolveId = typeof editionId === "function" ? editionId : () => editionId;

  createEffect(
    () => resolveId(),
    (id) => {
      if (!id) return;

      const byId = new Map(initialStock.map((item) => [item.id, item]));
      const publish = () => {
        const items = Array.from(byId.values());
        setStockItems(items);
        queryClient.setQueryData(productKeys.stock(id), items);
      };

      const program = inventoryStreamSessionEffect({
        editionId: id,
        onSnapshot(items) {
          byId.clear();
          for (const item of items) byId.set(item.id, item);
          if (cart.applyStock(id, byId)) options?.onCartReduced?.();
          publish();
        },
        onStockUpdate(item) {
          const previous = byId.get(item.id);
          byId.set(item.id, item);
          if (cart.applyStock(id, new Map([[item.id, item]]))) options?.onCartReduced?.();
          if (previous?.stock !== item.stock || previous.item_type !== item.item_type) publish();
        },
        onConnectionChange: options?.onConnectionChange,
        retrySchedule: options?.retrySchedule,
        apiBaseUrl: options?.apiBaseUrl,
        EventSourceClass: options?.EventSourceClass,
      });

      const fiber = Effect.runFork(program);

      return () => {
        Effect.runFork(Fiber.interrupt(fiber));
        options?.onConnectionChange?.(false);
      };
    },
  );

  return stockItems;
}
