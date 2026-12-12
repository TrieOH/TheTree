import type { JSX } from "@solidjs/web";
import { Button, EmptyState } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import Plus from "~icons/lucide/plus";
import fingerprint from "@/features/home/fingerprint.svg?url";

export function DirectoryEmptyState(props: {
  icon: JSX.Element;
  title: string;
  description: string;
  plural: string;
  actionLabel: string;
  create: () => void;
  clear?: () => void;
  clearLabel?: string;
}) {
  return (
    <div
      role="status"
      class="relative isolate overflow-hidden rounded-xl border border-border bg-card"
    >
      <img
        src={fingerprint}
        alt=""
        class="pointer-events-none absolute -right-20 top-1/2 -z-10 w-80 -translate-y-1/2 rotate-12 opacity-15 lg:opacity-45"
      />
      <EmptyState
        variant="plain"
        class="px-5 py-12 sm:py-16 [&_h3]:font-heading"
        glow={false}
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
              <Button class="h-10" variant="outline" onClick={props.clear}>
                {props.clearLabel ?? "Clear search"}
              </Button>
            </Show>
            <Button class="h-10" onClick={props.create}>
              <Plus class="size-4" />
              {props.actionLabel}
            </Button>
          </div>
        }
      />
    </div>
  );
}
