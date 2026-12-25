import { For, Show, createMemo } from "solid-js";
import { tagAnchor } from "@/features/api-reference/model";
import type { ProblemStats } from "@/features/metrics/model";
import { Chapter, Readout } from "@/shared/charts/Chapter";
import { squarify } from "@/shared/charts/geometry";
import { createReader } from "@/shared/charts/reader";
import { createWidth } from "@/shared/charts/width";
import type { ApiArea } from "../../overview";

/** Every endpoint of the API by area, as a treemap that opens the API reference. */
export function Areas(props: { service: string; color: string; areas: readonly ApiArea[]; problems: readonly ProblemStats[] }) {
  const { ref, width } = createWidth();
  const height = () => (width() < 520 ? 300 : 200);
  const reader = createReader("area-read");
  const says = (area: ApiArea) => `${area.label}: ${area.count} ${area.count === 1 ? "endpoint" : "endpoints"}`;
  const total = () => props.areas.reduce((sum, area) => sum + area.count, 0);
  const tiles = createMemo(() => squarify(props.areas, (area) => area.count, width(), height()), { name: "area-tiles" });

  return (
    <Chapter
      title="What it offers"
      say={
        <>
          <p>
            <b>
              {total()} endpoints
            </b>{" "}
            in {props.areas.length} areas. Pick one to read it.
          </p>
          <Show when={props.problems.length > 0}>
            <div>
              <p class="mb-1 text-[13px]">Errors people hit this week</p>
              <ul class="space-y-1 text-[13px]">
                <For each={props.problems.slice(0, 4)}>
                  {(problem) => (
                    <li>
                      <a class="flex justify-between gap-3 hover:text-foreground" href={`/problems/${props.service}/${problem.problem}`}>
                        <span class="truncate font-mono text-[12px]">{problem.problem}</span>
                        <b class="tabular-nums">{problem.count}</b>
                      </a>
                    </li>
                  )}
                </For>
              </ul>
            </div>
          </Show>
        </>
      }
    >
      <div ref={ref} class="flex flex-col">
        <svg
          ref={reader.ref}
          width="100%"
          height={height()}
          viewBox={`0 0 ${width()} ${height()}`}
          role="group"
          aria-label="Endpoints by area"
          class="block"
        >
          <For each={tiles()}>
            {(tile, i) => {
              const named = () => tile.width > tile.item.label.length * 7.6 + 18 && tile.height > 26;
              return (
                // The <g> makes Solid build the link as SVG; on its own, <a> is an HTML one.
                <g>
                <a
                  href={`/services/${props.service}/api#${tagAnchor(tile.item.tag)}`}
                  aria-label={`${tile.item.label}, ${tile.item.count} endpoints`}
                  data-part={says(tile.item)}
                  // Too small for its name: a finger reads it before it opens.
                  data-tap-first={named() ? undefined : ""}
                  class="group outline-none"
                >
                  <title>{says(tile.item)}</title>
                  <rect
                    x={tile.x + 1.5}
                    y={tile.y + 1.5}
                    width={Math.max(1, tile.width - 3)}
                    height={Math.max(1, tile.height - 3)}
                    rx="5"
                    fill={props.color}
                    fill-opacity={reader.part() === says(tile.item) ? 0.75 : Math.max(0.13, 0.5 - i() * 0.035)}
                    class="group-hover:[fill-opacity:0.75] group-focus-visible:stroke-ring group-focus-visible:stroke-2"
                  />
                  <Show
                    when={named()}
                    fallback={
                      <Show when={tile.width > 20 && tile.height > 20}>
                        <text x={tile.x + tile.width / 2} y={tile.y + tile.height / 2 + 4} text-anchor="middle" fill="var(--foreground)" font-size="12">
                          {tile.item.count}
                        </text>
                      </Show>
                    }
                  >
                    <text x={tile.x + 11} y={tile.y + 21} fill="var(--foreground)" font-size="13.5" font-weight="600">
                      {tile.item.label}
                    </text>
                    <Show when={tile.height > 46}>
                      <text x={tile.x + 11} y={tile.y + 39} fill="var(--foreground)" fill-opacity="0.75" font-size="12">
                        {tile.item.count}
                      </text>
                    </Show>
                  </Show>
                </a>
                </g>
              );
            }}
          </For>
        </svg>
        <div class="hidden touch:order-first touch:block">
          <Readout text={reader.part() && `${reader.part()}. Tap it again to open it.`} idle="Tap an area to open it." />
        </div>
      </div>
    </Chapter>
  );
}
