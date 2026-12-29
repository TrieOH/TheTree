import type { JSX } from "@solidjs/web";
import type { ParentProps } from "solid-js";

/** Icon, title and description, with the action at the end. */
export function SettingRow(
  props: ParentProps<{
    icon: JSX.Element;
    title: string;
    description: string;
  }>,
) {
  return (
    <section class="flex flex-wrap items-center gap-x-3.5 gap-y-3 rounded-xl border border-border bg-card p-4 text-sm sm:px-5">
      <span class="shrink-0 text-muted-foreground [&_svg]:size-5">
        {props.icon}
      </span>
      <div class="min-w-44 flex-1">
        <h2 class="font-semibold">{props.title}</h2>
        <p class="mt-1 text-[13px] text-muted-foreground">
          {props.description}
        </p>
      </div>
      {props.children}
    </section>
  );
}
