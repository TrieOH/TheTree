import type { JSX } from "@solidjs/web";
import { cn } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import {
  describeFailure,
  RetryButton,
} from "@/features/admin/shell/LoadError";

/** Icon + title + description row, with an optional trailing action. */
export function SettingRow(props: {
  icon: JSX.Element;
  title: JSX.Element;
  description?: JSX.Element;
  children?: JSX.Element;
  wrap?: boolean;
  class?: string;
}) {
  return (
    <section
      class={cn(
        "ix-setting-row rounded-2xl border border-border bg-card",
        props.wrap && "flex-wrap",
        props.class,
      )}
    >
      <span class="shrink-0 text-muted-foreground">{props.icon}</span>
      <div class={props.wrap ? "min-w-36 flex-1" : "min-w-0 flex-1"}>
        <h2 class="font-semibold">{props.title}</h2>
        {props.description && (
          <div class="mt-1 text-xs leading-relaxed wrap-anywhere text-muted-foreground">
            {props.description}
          </div>
        )}
      </div>
      {props.children}
    </section>
  );
}

/** The same row when what it depends on failed to load. */
export function SettingRowError(props: {
  icon: JSX.Element;
  title: string;
  /** What is missing, to complete "Could not load …". */
  what: string;
  error: unknown;
  onRetry: () => void;
}) {
  const failure = () => describeFailure(props.error, props.what);
  return (
    <div role="alert" class="@container">
      <SettingRow
        icon={props.icon}
        title={props.title}
        description={`${failure().title}. ${failure().reason}`}
      >
        <Show when={!failure().final}>
          <RetryButton onRetry={props.onRetry} />
        </Show>
      </SettingRow>
    </div>
  );
}
