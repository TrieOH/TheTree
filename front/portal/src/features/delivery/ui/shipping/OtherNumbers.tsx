import { Table } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import type { CiMetricStat } from "../../model";
import { formatMetric } from "../../stats";

/** Everything else the release measured, folded away: rarely needed, but nowhere else. */
export function OtherNumbers(props: { items: readonly CiMetricStat[] }) {
  return (
    <Show when={props.items.length > 0}>
      <details class="mb-9 border-y border-border [&[open]>summary]:mb-3">
        <summary class="cursor-pointer py-3 font-medium hover:text-accent">Every other number a release records ({props.items.length})</summary>
        <div class="overflow-x-auto pb-4">
          <Table
            caption="Other numbers"
            class="text-[13.5px]"
            density="compact"
            items={props.items}
            columns={[
              {
                id: "name",
                header: "Number",
                cell: (m) => (
                  <>
                    <span class="text-muted-foreground">{m.source} </span>
                    {m.name.replaceAll("_", " ")}
                    <For each={Object.entries(m.labels)}>
                      {([key, value]) => (
                        <span class="ml-2 rounded bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
                          {key}={value}
                        </span>
                      )}
                    </For>
                  </>
                ),
              },
              { id: "last", header: "Last", align: "right", class: "tabular-nums", cell: (m) => formatMetric(m.name, m.last) },
              {
                id: "median",
                header: "Usually",
                align: "right",
                class: "tabular-nums text-muted-foreground",
                cell: (m) => formatMetric(m.name, m.median),
              },
            ]}
          />
        </div>
      </details>
    </Show>
  );
}
