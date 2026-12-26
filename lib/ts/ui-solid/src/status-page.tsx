import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";
import { cn } from "./lib/cn";

export interface StatusPageProps {
  /** Pass an icon element. */
  icon?: JSX.Element;
  title: JSX.Element;
  description?: JSX.Element;
  /** Buttons or links that lead out of here. */
  actions?: JSX.Element;
  class?: string;
}

/** Takes the place of a page that can't be shown: not found, no access or failed to load. */
export function StatusPage(props: StatusPageProps) {
  return (
    <section
      role="alert"
      class={cn(
        "mx-auto flex min-h-[60svh] w-full max-w-md flex-col items-center justify-center px-6 py-12 text-center text-foreground",
        props.class,
      )}
    >
      <Show when={props.icon}>
        <span
          aria-hidden="true"
          class="mb-5 grid size-12 place-items-center rounded-full bg-primary/10 text-primary [&>svg]:size-5.5"
        >
          {props.icon}
        </span>
      </Show>
      <h1 class="font-heading text-2xl leading-tight font-semibold tracking-tight text-balance">
        {props.title}
      </h1>
      <Show when={props.description}>
        <p class="mt-2 text-sm leading-relaxed text-pretty text-muted-foreground">
          {props.description}
        </p>
      </Show>
      <Show when={props.actions}>
        <div class="mt-6 flex flex-wrap items-center justify-center gap-2">
          {props.actions}
        </div>
      </Show>
    </section>
  );
}
