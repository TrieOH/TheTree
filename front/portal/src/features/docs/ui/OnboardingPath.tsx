import { Link } from "@tanstack/solid-router";
import { For } from "solid-js";
import type { DocLink } from "../catalog";

/** The onboarding docs as stops on one line, in reading order. */
export function OnboardingPath(props: { docs: readonly DocLink[] }) {
  return (
    <ol class="relative before:absolute before:bottom-7 before:left-1.5 before:top-6 before:w-0.5 before:bg-border">
      <For each={props.docs}>
        {(doc) => (
          <li>
            <Link
              to="/docs/$category/$slug"
              params={{ category: doc.category, slug: doc.slug }}
              class="group relative grid items-baseline gap-x-[18px] gap-y-0.5 py-3.5 pl-[34px] sm:grid-cols-[210px_minmax(0,1fr)]"
            >
              <i class="absolute left-0 top-[19px] size-3.5 rounded-full border-2 border-accent bg-background group-hover:bg-accent" />
              <b class="font-heading text-[17px] font-semibold leading-snug tracking-[-0.025em] group-hover:text-accent">{doc.meta.title}</b>
              <span class="text-muted-foreground">{doc.meta.summary}</span>
            </Link>
          </li>
        )}
      </For>
    </ol>
  );
}
