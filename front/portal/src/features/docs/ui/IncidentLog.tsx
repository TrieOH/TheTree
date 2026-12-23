import { Link } from "@tanstack/solid-router";
import { For, Show } from "solid-js";
import { formatDate } from "../adr";
import { statusWord, type DocLink } from "../catalog";
import { durationOf, serviceName, severityLabel, severityOf } from "../incident";
import type { DocMeta } from "../types";
import { DatedRow } from "./Page";

/** `Medium severity, lasted 14 days, hit Payssage` */
function factsOf(meta: DocMeta): string {
  const severity = severityOf(meta);
  const lasted = durationOf(meta);
  return [severity && severityLabel(severity), lasted && `lasted ${lasted}`, meta.services?.length && `hit ${meta.services.map(serviceName).join(", ")}`]
    .filter(Boolean)
    .join(", ");
}

/** Incident reports, newest first. */
export function IncidentLog(props: { docs: readonly DocLink[] }) {
  return (
    <ol class="divide-y divide-border border-y border-border">
      <For each={props.docs}>
        {(doc) => (
          <li>
            <Link to="/docs/$category/$slug" params={{ category: "incident-reports", slug: doc.slug }} class="group block">
              <DatedRow date={<time datetime={doc.meta.date}>{formatDate(doc.meta.date)}</time>}>
                <b class="mb-1 block font-heading text-[18px] font-semibold leading-snug tracking-[-0.025em] group-hover:text-accent">
                  {doc.meta.title ?? doc.slug}
                </b>
                <p class="max-w-[62ch] text-muted-foreground">{doc.meta.summary}</p>
                <small class="mt-1.5 block text-[13px] text-muted-foreground">
                  <Show when={statusWord(doc.meta.status) !== "resolved"}>
                    <span class="font-medium text-warn">Not over yet. </span>
                  </Show>
                  {factsOf(doc.meta)}
                </small>
              </DatedRow>
            </Link>
          </li>
        )}
      </For>
    </ol>
  );
}
