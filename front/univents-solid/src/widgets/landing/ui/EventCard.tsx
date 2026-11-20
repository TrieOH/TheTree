import type { JSX } from "@solidjs/web";
import { Link } from "@tanstack/solid-router";
import { cn } from "@trieoh/ui-solid";
import type { Event } from "@trieoh/univents-api/schemas";
import { Show } from "solid-js";
import ArrowUpRight from "~icons/lucide/arrow-up-right";
import { resolveStorageUrl } from "@/shared/lib/storage-url";
import { Reveal } from "@/shared/ui/Reveal";

const ArrowIcon = ArrowUpRight as unknown as () => JSX.Element;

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
          "group relative block min-w-0 overflow-hidden rounded-2xl border border-border bg-card transition-all duration-300 ease-out hover:-translate-y-1 hover:shadow-lg hover:shadow-foreground/5",
          props.class,
        )}
      >
        <div class="relative aspect-4/3 overflow-hidden bg-muted">
          <Show
            when={visual()}
            fallback={
              <div class="flex h-full items-center justify-center bg-linear-to-br from-muted to-muted/50">
                <div class="flex size-20 items-center justify-center rounded-full border-2 border-dashed border-border/50">
                  <span class="text-2xl font-semibold text-muted-foreground/40">
                    {props.event.acronym ?? props.event.full_name.charAt(0)}
                  </span>
                </div>
              </div>
            }
          >
            {(src) => (
              <img
                class="h-full w-full object-cover transition-transform duration-700 group-hover:scale-105"
                src={src()}
                alt=""
                loading={props.index !== undefined && props.index < 4 ? "eager" : "lazy"}
              />
            )}
          </Show>
          <div class="absolute right-3 top-3 opacity-0 transition-opacity duration-300 group-hover:opacity-100 group-focus-visible:opacity-100">
            <div class="flex size-8 items-center justify-center rounded-full bg-background/90 backdrop-blur-sm">
              <ArrowIcon />
            </div>
          </div>
        </div>
        <div class="space-y-1.5 p-4 md:p-5">
          <Show when={props.event.acronym}>
            <span class="text-xs font-medium text-muted-foreground">
              {props.event.acronym}
            </span>
          </Show>
          <h3 class="line-clamp-2 text-base font-semibold leading-snug tracking-tight text-foreground md:text-lg">
            {props.event.full_name}
          </h3>
          <Show when={props.event.description}>
            <p class="line-clamp-2 text-xs leading-relaxed text-muted-foreground md:text-sm">
              {props.event.description}
            </p>
          </Show>
        </div>
      </Link>
    </Reveal>
  );
}
