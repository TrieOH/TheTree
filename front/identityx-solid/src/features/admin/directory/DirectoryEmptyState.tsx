import type { JSX } from "@solidjs/web";
import { Button } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import Plus from "~icons/lucide/plus";
import { AdminEmptyState } from "../shell/AdminEmptyState";

export function DirectoryEmptyState(props: {
  icon: JSX.Element;
  title: string;
  description: string;
  plural: string;
  actionLabel: string;
  /** Leave out when the person cannot create anything here. */
  create?: () => void;
  clear?: () => void;
  clearLabel?: string;
}) {
  return (
    <AdminEmptyState
      icon={props.icon}
      title={props.clear ? "No results" : props.title}
      description={
        props.clear
          ? `No ${props.plural} match your filters.`
          : props.description
      }
      action={
        <div class="flex flex-wrap items-center justify-center gap-2">
          <Show when={props.clear}>
            <Button variant="outline" onClick={props.clear}>
              {props.clearLabel ?? "Clear search"}
            </Button>
          </Show>
          <Show when={props.create}>
            <Button onClick={props.create}>
              <Plus class="size-4" />
              {props.actionLabel}
            </Button>
          </Show>
        </div>
      }
    />
  );
}
