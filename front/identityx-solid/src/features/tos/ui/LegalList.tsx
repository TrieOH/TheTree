import type { JSX } from "@solidjs/web";
import type { QueryObserverResult } from "@tanstack/query-core";
import { EmptyState, Skeleton } from "@trieoh/ui-solid";
import { Match, Switch, type Accessor } from "solid-js";
import { LoadError } from "@/features/admin/shell/LoadError";

export function LegalList<T>(props: {
  query: Accessor<QueryObserverResult<T[], Error>>;
  what: string;
  emptyTitle: string;
  emptyDescription: string;
  children: JSX.Element;
}) {
  return (
    <Switch fallback={
      <EmptyState
        variant="plain"
        glow={false}
        class="[&_h3]:font-heading [&_h3]:text-sm [&_p]:text-xs"
        title={props.emptyTitle}
        description={props.emptyDescription}
      />
    }>
      <Match when={props.query().isPending}><ListSkeleton /></Match>
      <Match when={props.query().data?.length}>{props.children}</Match>
      <Match when={props.query().isError}>
        <LoadError
          variant="plain"
          what={props.what}
          error={props.query().error}
          onRetry={() => void props.query().refetch()}
        />
      </Match>
    </Switch>
  );
}

function ListSkeleton() {
  return (
    <div class="space-y-3 p-4 sm:p-5">
      <Skeleton class="h-10 w-full" />
      <Skeleton class="h-10 w-full" />
      <Skeleton class="h-10 w-full" />
    </div>
  );
}
