import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";

/** The title of a part of a page, with its buttons at the end. */
export const SectionHeader = (props: {
  title: string;
  description?: string;
  children?: JSX.Element;
}) => (
  <header class="mb-3 flex flex-wrap items-center justify-between gap-3">
    <div class="min-w-0">
      <h2 class="font-heading text-lg font-semibold tracking-tight">
        {props.title}
      </h2>
      <Show when={props.description}>
        <p class="mt-0.5 text-[13px] text-muted-foreground">
          {props.description}
        </p>
      </Show>
    </div>
    {props.children}
  </header>
);
