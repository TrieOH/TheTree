import type { JSX } from "@solidjs/web";
import { Button, EmptyState, Skeleton } from "@trieoh/ui-solid";
import { Match, Switch, type ParentProps } from "solid-js";
import Lock from "~icons/lucide/lock-keyhole";
import { httpStatus } from "@/shared/lib/api-response";

/** Shows what a query came to, and its children once there is something. */
export function QueryState(
  props: ParentProps<{
    query: {
      isPending: boolean;
      isError: boolean;
      error: unknown;
      refetch: () => unknown;
    };
    /** With its article, like "as transações". */
    noun: string;
    /** Shown while it loads, in place of one block. */
    skeleton?: JSX.Element;
    empty?: boolean;
    emptyState?: JSX.Element;
  }>,
) {
  return (
    <Switch fallback={props.children}>
      <Match when={props.query.isPending}>
        <div
          role="status"
          aria-label={`Carregando ${props.noun}…`}
          class="late"
        >
          {props.skeleton ?? <Skeleton class="h-72 w-full rounded-xl" />}
        </div>
      </Match>
      <Match when={props.query.isError && httpStatus(props.query.error) === 403}>
        <EmptyState
          glow={false}
          icon={<Lock class="size-6 text-ink" />}
          title="Sua permissão não inclui esta página"
          description="Peça acesso a quem administra a organização desta carteira."
        />
      </Match>
      <Match when={props.query.isError}>
        <EmptyState
          glow={false}
          title={`Não foi possível carregar ${props.noun}`}
          action={
            <Button variant="outline" onClick={() => void props.query.refetch()}>
              Tentar novamente
            </Button>
          }
        />
      </Match>
      <Match when={props.empty}>{props.emptyState}</Match>
    </Switch>
  );
}
