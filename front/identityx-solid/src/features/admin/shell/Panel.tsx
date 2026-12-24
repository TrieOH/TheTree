import type { QueryObserverResult } from "@tanstack/query-core";
import { Button, Skeleton } from "@trieoh/ui-solid";
import { Show, type Accessor } from "solid-js";
import type { JSX } from "@solidjs/web";

import { PanelError, httpStatus } from "./errors";

export function Panel<T>(props: {
  query: Accessor<QueryObserverResult<T, Error>>;
  children: (data: Accessor<T>, reload: () => void) => JSX.Element;
}) {
  const reload = () => void props.query().refetch();
  const hasData = () => props.query().data !== undefined;
  const errorMessage = () => {
    const err = props.query().error;
    if (httpStatus(err) === 404) return "Not found or no access.";
    return err instanceof PanelError
      ? err.message
      : "Could not load this section.";
  };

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
          <div role="alert">
            {errorMessage()}{" "}
            <Button variant="outline" onClick={reload}>
              Try again
            </Button>
          </div>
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
