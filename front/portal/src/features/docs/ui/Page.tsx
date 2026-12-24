import type { JSX } from "@solidjs/web";
import { Link } from "@tanstack/solid-router";
import { cn } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import { REPO_URL } from "@/features/catalog/services";
import { OutLink } from "@/shared/ui/out-link";

/** A page that lists docs. */
export function DocsPage(props: { title: string; says?: JSX.Element; children: JSX.Element }) {
  return (
    <div class="mx-auto max-w-[1080px] px-4 pb-12 pt-7 sm:px-8">
      <h1 class="font-heading text-[28px] font-semibold leading-tight tracking-[-0.045em]">{props.title}</h1>
      <Show when={props.says}>
        <p class="mt-1 text-muted-foreground">{props.says}</p>
      </Show>
      <div class="mt-5">{props.children}</div>
    </div>
  );
}

export interface Stop {
  title: string;
  href: string;
}

/** A page to read, start to end. */
export function Reading(props: {
  /** Small line above the title: what this is, from when. */
  eyebrow: JSX.Element;
  title?: string;
  lead?: string;
  /** The file in the repo. */
  file: string;
  /** The pages it's read with, itself included. */
  stops?: readonly Stop[];
  next?: { label: string; note: string; href: string };
  children: JSX.Element;
}) {
  const at = () => props.stops?.findIndex((stop) => stop.title === props.title) ?? -1;
  return (
    <div class="mx-auto max-w-[680px] px-4 pb-14 pt-7 sm:px-5 lg:pt-9">
      <Show when={(props.stops?.length ?? 0) > 1}>
        <nav aria-label="Pages in this guide" class="mb-4 flex gap-1">
          <For each={props.stops} keyed={(stop) => stop.href}>
            {(stop, i) => (
              <Link
                to={stop().href as never}
                title={stop().title}
                aria-label={stop().title}
                class="group flex-1 py-2 focus-visible:outline-2 focus-visible:outline-ring"
              >
                <i class={cn("block h-1 rounded-full group-hover:bg-foreground", i() <= at() ? "bg-accent" : "bg-border")} />
              </Link>
            )}
          </For>
        </nav>
      </Show>
      <div class="flex items-baseline justify-between gap-4 text-[13px] text-muted-foreground">
        <p>{props.eyebrow}</p>
        <OutLink href={`${REPO_URL}/blob/main/${props.file}`} class="shrink-0">
          GitHub
        </OutLink>
      </div>
      <h1 class="mb-3 mt-1 text-balance font-heading text-[28px] font-semibold leading-[1.15] tracking-[-0.045em] sm:text-[34px]">{props.title}</h1>
      <Show when={props.lead}>
        <p class="mb-7 text-[18px] leading-relaxed">{props.lead}</p>
      </Show>
      {props.children}
      <Show when={props.next}>
        {(next) => (
          <Link to={next().href as never} class="mt-9 flex items-baseline justify-between gap-5 border-t border-border py-4 font-medium hover:text-accent">
            <span class="min-w-0">{next().label}</span>
            <span class="shrink-0 text-[13px] font-normal tabular-nums text-muted-foreground">{next().note}</span>
          </Link>
        )}
      </Show>
    </div>
  );
}

/** A dated row: the date in the margin, the thing beside it. */
export function DatedRow(props: { date: JSX.Element; children: JSX.Element }) {
  return (
    <div class="grid gap-x-5 gap-y-1 py-[18px] sm:grid-cols-[150px_minmax(0,1fr)]">
      <div class="text-[13.5px] text-muted-foreground max-sm:flex max-sm:gap-3 sm:pt-0.5">{props.date}</div>
      <div class="min-w-0">{props.children}</div>
    </div>
  );
}
