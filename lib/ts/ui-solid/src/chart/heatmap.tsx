import { createMemo, createSignal, For } from "solid-js";
import { cn } from "../lib/cn";

export interface HeatmapHeader {
  /** Read by screen readers and in the line above the cells. */
  label: string;
  /** Shown next to the cells. An empty one leaves the place blank. */
  short?: string;
}

export interface HeatmapProps {
  /** Read by screen readers; not shown. */
  caption: string;
  rows: readonly HeatmapHeader[];
  columns: readonly HeatmapHeader[];
  /** One list per row, with one number per column. */
  values: readonly (readonly number[])[];
  valueFormatter?: (value: number) => string;
  /** Comes before the biggest value, shown while no cell is pointed at. */
  peakLabel?: string;
  lessLabel?: string;
  moreLabel?: string;
  /** Of each cell, in pixels. Defaults to 24. */
  cellHeight?: number;
  class?: string;
}

const steps = [
  "bg-foreground/5",
  "bg-accent/20",
  "bg-accent/40",
  "bg-accent/65",
  "bg-accent",
];

/** Two dimensions in a grid, like weekday and hour. A cell is stronger the bigger its value. */
export function Heatmap(props: HeatmapProps) {
  const format = (value: number) =>
    props.valueFormatter?.(value) ?? value.toLocaleString("pt-BR");
  const valid = (value?: number) =>
    value !== undefined && Number.isFinite(value) && value > 0 ? value : 0;
  const grid = createMemo(() =>
    props.rows.map((_, row) =>
      props.columns.map((_, column) => valid(props.values[row]?.[column])),
    ),
  );
  const biggest = createMemo(() => Math.max(0, ...grid().flat()));
  const step = (value: number) =>
    steps[
      biggest() ? Math.ceil((value / biggest()) * (steps.length - 1)) : 0
    ];
  const [pointed, setPointed] = createSignal<[row: number, column: number]>();
  const peak = createMemo((): [number, number] | undefined => {
    if (!biggest()) return;
    const row = grid().findIndex((values) => values.includes(biggest()));
    return [row, grid()[row].indexOf(biggest())];
  });
  const read = ([row, column]: [number, number]) =>
    `${props.rows[row]?.label}, ${props.columns[column]?.label}: ${format(grid()[row]?.[column] ?? 0)}`;
  const reading = () => {
    const cell = pointed();
    if (cell) return read(cell);
    const top = peak();
    return top ? `${props.peakLabel ?? "Maior valor"}: ${read(top)}` : "";
  };
  return (
    <div class={cn("min-w-0", props.class)}>
      <p
        aria-hidden="true"
        class="min-h-4 text-xs text-muted-foreground tabular-nums"
      >
        {reading()}
      </p>
      <table
        class="mt-2 w-full table-fixed border-separate border-spacing-0.5 text-[11px] text-muted-foreground"
        onPointerLeave={() => setPointed(undefined)}
      >
        <caption class="sr-only">{props.caption}</caption>
        <thead>
          <tr>
            <td class="w-9" />
            <For each={props.columns}>
              {(column) => (
                <th
                  scope="col"
                  class="overflow-visible pb-1 text-left font-normal whitespace-nowrap"
                >
                  <span class="sr-only">{column.label}</span>
                  <span aria-hidden="true">{column.short}</span>
                </th>
              )}
            </For>
          </tr>
        </thead>
        <tbody>
          <For each={props.rows}>
            {(row, rowIndex) => (
              <tr>
                <th scope="row" class="pr-1 text-left font-normal">
                  <span class="sr-only">{row.label}</span>
                  <span aria-hidden="true">{row.short ?? row.label}</span>
                </th>
                <For each={props.columns}>
                  {(_, columnIndex) => {
                    const value = () =>
                      grid()[rowIndex()]?.[columnIndex()] ?? 0;
                    return (
                      <td
                        class="rounded-[3px] p-0 hover:outline-2 hover:outline-foreground/70"
                        style={{ height: `${props.cellHeight ?? 24}px` }}
                        onPointerEnter={() =>
                          setPointed([rowIndex(), columnIndex()])
                        }
                      >
                        <span
                          class={cn(
                            "block size-full rounded-[3px]",
                            step(value()),
                          )}
                        />
                        <span class="sr-only">{format(value())}</span>
                      </td>
                    );
                  }}
                </For>
              </tr>
            )}
          </For>
        </tbody>
      </table>
      <div
        aria-hidden="true"
        class="mt-2 flex items-center justify-end gap-1 text-[11px] text-muted-foreground"
      >
        {props.lessLabel ?? "Menos"}
        <For each={steps}>
          {(color) => <span class={cn("size-2.5 rounded-[2px]", color)} />}
        </For>
        {props.moreLabel ?? "Mais"}
      </div>
    </div>
  );
}
