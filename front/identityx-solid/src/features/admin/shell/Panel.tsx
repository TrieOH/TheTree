import type { QueryObserverResult } from "@tanstack/query-core";
import { Skeleton } from "@trieoh/ui-solid";
import { Show, type Accessor } from "solid-js";
import type { JSX } from "@solidjs/web";

import { LoadError } from "./LoadError";

export function Panel<T>(props: {
  query: Accessor<QueryObserverResult<T, Error>>;
  /** What it shows, for the error: "Could not load …". */
  what?: string;
  children: (data: Accessor<T>, reload: () => void) => JSX.Element;
}) {
  const reload = () => void props.query().refetch();
  const hasData = () => props.query().data !== undefined;

  return (
    <div class="relative">
      <Show when={props.query().isFetching && hasData()}>
        <div
          role="status"
          aria-label="Loading section"
          class="absolute -top-3 h-0.5 w-full rounded-full bg-accent/60"
        />
      </Show>
      <Show
        when={!props.query().isError || hasData()}
        fallback={
          <LoadError
            what={props.what ?? "this section"}
            error={props.query().error}
            onRetry={reload}
          />
        }
      >
        <Show
          when={hasData()}
          fallback={<Skeleton class="h-44 w-full rounded-xl" />}
        >
          {props.children(() => props.query().data as T, reload)}
        </Show>
      </Show>
    </div>
  );
}
