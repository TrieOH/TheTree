import type { JSX } from "@solidjs/web";

/** Icon + title + description row, with an optional trailing action. */
export function SettingRow(props: {
  icon: JSX.Element;
  title: string;
  description?: JSX.Element;
  children?: JSX.Element;
  wrap?: boolean;
}) {
  return (
    <section
      class={
        "ix-setting-row rounded-2xl border border-border bg-card" +
        (props.wrap ? " flex-wrap" : "")
      }
    >
      <span class="shrink-0 text-muted-foreground">{props.icon}</span>
      <div class={props.wrap ? "min-w-36 flex-1" : "min-w-0 flex-1"}>
        <h2 class="font-semibold">{props.title}</h2>
        {props.description && (
          <p class="mt-1 text-xs leading-relaxed text-muted-foreground">
            {props.description}
          </p>
        )}
      </div>
      {props.children}
    </section>
  );
}
