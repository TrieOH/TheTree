import { For, Show, createMemo } from "solid-js";
import { Loading } from "./loading";
import { cn } from "./lib/cn";
export interface DashboardBarListItem {
  id: string;
  label: string;
  value: number;
  detail?: string;
  /** Tailwind background class, matching existing Univents dashboards. */
  color?: string;
  /** Tailwind classes of a dot before the label. */
  marker?: string;
  /** A line under the bar. */
  hint?: string;
}
export interface DashboardBarListProps {
  items: readonly DashboardBarListItem[];
  maxValue?: number;
  total?: number;
  showPercentage?: boolean;
  valueFormatter?: (value: number) => string;
  emptyMessage?: string;
  loading?: boolean;
  /** "sm" fits a long list in a small panel. Defaults to "md". */
  size?: "sm" | "md";
  /** Makes each item a button. */
  onSelect?: (id: string) => void;
  /** Hover text of those buttons, like "Ver na lista". */
  selectLabel?: string;
  class?: string;
}
export function DashboardBarList(props: DashboardBarListProps) {
  const values = createMemo(() =>
    props.items.map((item) => (Number.isFinite(item.value) ? item.value : 0)),
  );
  const maximum = () =>
    props.maxValue !== undefined &&
    Number.isFinite(props.maxValue) &&
    props.maxValue > 0
      ? props.maxValue
      : Math.max(1, ...values());
  const total = () =>
    props.total !== undefined && Number.isFinite(props.total) && props.total > 0
      ? props.total
      : 0;
  const small = () => props.size === "sm";
  return (
    <div class={cn("min-w-0", props.class)}>
      <Show
        when={!props.loading}
        fallback={<Loading size="sm" tone="muted" class="min-h-24" />}
      >
        <Show
          when={props.items.length > 0}
          fallback={
            <p class="text-sm text-muted-foreground">
              {props.emptyMessage ?? "Nenhum dado disponível."}
            </p>
          }
        >
          <ul class={small() ? "space-y-0.5" : "space-y-4"}>
            <For each={props.items} keyed={(item) => item.id}>
              {(item, index) => {
                const value = () => values()[index()] ?? 0;
                const width = () =>
                  Math.max(0, Math.min(100, (value() / maximum()) * 100));
                const percent = () =>
                  `${total() ? ((value() / total()) * 100).toFixed(0) : 0}%`;
                const row = () => (
                  <>
                    <span
                      class={cn(
                        "flex min-w-0 justify-between gap-x-3 gap-y-1",
                        small()
                          ? "items-center text-[13px]"
                          : "flex-wrap items-start text-xs",
                      )}
                    >
                      <span
                        class={cn(
                          "flex min-w-0 items-center gap-2",
                          small() ? "truncate" : "font-medium wrap-anywhere",
                        )}
                      >
                        <Show when={item().marker}>
                          <span
                            aria-hidden="true"
                            class={cn(
                              "size-2 shrink-0 rounded-full",
                              item().marker,
                            )}
                          />
                        </Show>
                        <span class={small() ? "truncate" : undefined}>
                          {item().label}
                        </span>
                      </span>
                      <span
                        class={cn(
                          "ml-auto shrink-0 tabular-nums",
                          !small() && "text-muted-foreground",
                        )}
                      >
                        {item().detail ??
                          props.valueFormatter?.(value()) ??
                          value()}
                        <Show when={props.showPercentage}>
                          <Show when={small()} fallback={` · ${percent()}`}>
                            <span class="ml-2 inline-block w-8 text-right text-muted-foreground">
                              {percent()}
                            </span>
                          </Show>
                        </Show>
                      </span>
                    </span>
                    <span
                      role="meter"
                      aria-label={item().label}
                      aria-valuemin={0}
                      aria-valuemax={maximum()}
                      aria-valuenow={Math.min(maximum(), Math.max(0, value()))}
                      aria-valuetext={item().detail ?? String(value())}
                      class={cn(
                        "block overflow-hidden rounded-full bg-muted",
                        small() ? "mt-1 h-1" : "h-2",
                      )}
                    >
                      <span
                        class={cn(
                          "block h-full rounded-full transition-[width] duration-300 motion-reduce:transition-none",
                          item().color ?? "bg-primary",
                        )}
                        style={{ width: `${width()}%` }}
                      />
                    </span>
                    <Show when={item().hint}>
                      <span class="mt-1.5 block text-xs text-muted-foreground tabular-nums">
                        {item().hint}
                      </span>
                    </Show>
                  </>
                );
                return (
                  <li class="min-w-0">
                    <Show
                      when={props.onSelect}
                      fallback={
                        <div class={small() ? "py-1" : "space-y-1.5"}>
                          {row()}
                        </div>
                      }
                    >
                      <button
                        type="button"
                        title={props.selectLabel}
                        class={cn(
                          "-mx-2 block w-[calc(100%+1rem)] rounded-md px-2 text-left transition-colors hover:bg-foreground/5 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none",
                          small() ? "py-1" : "space-y-1.5 py-1.5",
                        )}
                        onClick={() => props.onSelect?.(item().id)}
                      >
                        {row()}
                      </button>
                    </Show>
                  </li>
                );
              }}
            </For>
          </ul>
        </Show>
      </Show>
    </div>
  );
}
