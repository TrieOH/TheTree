import type { JSX } from "@solidjs/web";
import type { ParentProps } from "solid-js";

/** What waits for an answer of the person. With nothing in it, it takes no space. */
export const Notices = (props: ParentProps<{ label: string }>) => (
  <section
    aria-label={props.label}
    class="mb-5 divide-y divide-accent/25 rounded-xl border border-accent/35 bg-accent/7 empty:hidden"
  >
    {props.children}
  </section>
);

export const Notice = (
  props: ParentProps<{ icon: JSX.Element; actions?: JSX.Element }>,
) => (
  <div class="flex flex-wrap items-center gap-x-3 gap-y-3 px-4 py-3 text-sm sm:px-5">
    <span class="shrink-0 text-ink [&_svg]:size-4" aria-hidden="true">
      {props.icon}
    </span>
    <p class="min-w-48 flex-1">{props.children}</p>
    <div class="flex gap-2">{props.actions}</div>
  </div>
);
