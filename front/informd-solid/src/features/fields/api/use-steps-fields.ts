import { QueriesObserver, type QueryObserverOptions } from "@tanstack/query-core";
import { useQueryClient } from "@trieoh/front-core-solid";
import {
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  untrack,
  type Accessor,
} from "solid-js";
import type { FieldI } from "../model";
import { allStepsFieldsQueryOptions } from "./index";

/**
 * The fields of every step of a form, keyed by step id (the Solid stand-in for
 * React Query's `useQueries` over `allStepsFieldsQueryOptions`). Each step
 * keeps its own cache entry, so invalidating one step refetches only it.
 * Steps whose fields haven't loaded yet map to `[]`.
 */
export function useStepsFields(
  formId: Accessor<string>,
  stepIds: Accessor<readonly string[]>,
): Accessor<Record<string, FieldI[]>> {
  const client = useQueryClient();

  const queries = createMemo(
    () =>
      stepIds().map((stepId) => ({
        ...client.defaultQueryOptions(allStepsFieldsQueryOptions(formId(), stepId)),
        _optimisticResults: "optimistic" as const,
      })) as QueryObserverOptions[],
    { name: "useStepsFields.queries" },
  );

  const observer = untrack(() => new QueriesObserver(client, queries()));
  const [state, setState] = createSignal(
    untrack(() => observer.getCurrentResult()),
    { ownedWrite: true },
  );
  const unsubscribe = untrack(() => observer.subscribe((result) => setState(() => result)));

  createEffect(queries, (next) => untrack(() => observer.setQueries(next)));
  onCleanup(() => unsubscribe());

  return createMemo(
    () => {
      state(); // Cache/fetch notifications invalidate the map.
      const [results] = observer.getOptimisticResult(queries(), undefined);
      const map: Record<string, FieldI[]> = {};
      stepIds().forEach((stepId, i) => {
        map[stepId] = (results[i]?.data as FieldI[] | undefined) ?? [];
      });
      return map;
    },
    { name: "useStepsFields.byStep" },
  );
}
