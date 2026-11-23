import { eventMonogram } from "@/features/events/lib/event-monogram";
import { Link } from "@tanstack/solid-router";
import { cn } from "@trieoh/ui-solid";
import type { Event } from "@trieoh/univents-api/schemas";
import { Show } from "solid-js";
import ChevronRightIcon from "~icons/lucide/chevron-right";
import type { JSX } from "@solidjs/web";

const ChevronRight = ChevronRightIcon as unknown as (props: {
  class?: string;
}) => JSX.Element;
import { resolveStorageUrl } from "@/shared/lib/storage-url";
import { Reveal } from "@/shared/ui/Reveal";

export function EventCard(props: {
  event: Event;
  index?: number;
  /** Forwarded to `Reveal`; false when the card appeared because of a resize. */
  animate?: boolean;
  class?: string;
}) {
  const visual = () =>
    resolveStorageUrl(props.event.banner_url ?? props.event.logo_url);

  // A real link: it can be opened in a new tab, focused with Tab and is read as
  // a link by screen readers. The whole card is the click target.
  return (
    <Reveal
      delay={(props.index ?? 0) * 0.05}
      animate={props.animate}
      class="min-w-0"
    >
      <Link
        to="/events/$slug"
        params={{ slug: props.event.slug }}
        class={cn(
          "group relative flex min-w-0 items-center gap-3 overflow-hidden rounded-lg border p-2 md:block md:rounded-xl md:p-0 border-border bg-card transition-all duration-300 ease-out hover:-translate-y-0.5 hover:shadow-md hover:shadow-foreground/5",
          props.class,
        )}
      >
        <div class="relative size-11 shrink-0 overflow-hidden rounded-md bg-muted md:aspect-16/10 md:size-auto md:rounded-none">
          <Show
            when={visual()}
            fallback={
              <div class="flex h-full items-center justify-center bg-linear-to-br from-muted to-muted/50">
                <span class="text-sm font-semibold md:text-xl text-muted-foreground/40">
                  {eventMonogram(props.event.full_name, props.event.acronym)}
                </span>
              </div>
            }
          >
            {(src) => (
              <img
                class="h-full w-full object-cover transition-transform duration-500 group-hover:scale-105"
                src={src()}
                alt=""
                loading={props.index !== undefined && props.index < 4 ? "eager" : "lazy"}
              />
            )}
          </Show>
        </div>
        <div class="min-w-0 flex-1 space-y-0.5 md:p-3">
          <h3 class="line-clamp-1 text-sm font-semibold tracking-tight text-foreground">
            {props.event.full_name}
          </h3>
          <p class="line-clamp-1 text-xs text-muted-foreground">
            {props.event.acronym ?? props.event.description}
          </p>
        </div>
        <ChevronRight class="size-4 shrink-0 text-muted-foreground md:hidden" />
      </Link>
    </Reveal>
  );
}
