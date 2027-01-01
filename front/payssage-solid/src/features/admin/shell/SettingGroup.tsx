import type { ParentProps } from "solid-js";

/** `SettingRow`s about the same thing, together in one card with a title. */
export const SettingGroup = (props: ParentProps<{ title: string }>) => (
  <div>
    <h2 class="mb-2.5 font-heading text-lg font-semibold tracking-tight">
      {props.title}
    </h2>
    <div class="rounded-xl border border-border bg-card [&>section]:rounded-none [&>section]:border-0 [&>section]:bg-transparent [&>section+section]:border-t">
      {props.children}
    </div>
  </div>
);
