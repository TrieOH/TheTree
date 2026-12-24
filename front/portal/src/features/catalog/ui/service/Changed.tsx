import { For } from "solid-js";
import { pullUrl, type PullRequest } from "@/features/delivery/model";
import { Chapter } from "@/shared/charts/Chapter";
import { formatDate } from "@/shared/lib/time";
import { readPullTitle } from "../../overview";

/** The newest changes to this product that reached main. */
export function Changed(props: { pulls: readonly PullRequest[] }) {
  return (
    <Chapter title="What changed" say={<p>The newest changes in main, released or not.</p>}>
      <ul class="divide-y divide-border border-b border-border">
        <For each={props.pulls}>
          {(pull) => (
            <li>
              <a
                href={pullUrl(pull.number)}
                target="_blank"
                rel="noopener"
                class="flex items-baseline gap-3 py-2 hover:text-accent"
              >
                <span class="min-w-0 flex-1 sm:truncate">{readPullTitle(pull.title).text}</span>
                <span class="shrink-0 text-[13px] tabular-nums text-muted-foreground">
                  #{pull.number}, {formatDate(new Date(pull.mergedAt!))}
                </span>
              </a>
            </li>
          )}
        </For>
      </ul>
    </Chapter>
  );
}
