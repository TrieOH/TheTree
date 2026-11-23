import type { JSX } from "@solidjs/web";
import { Link } from "@tanstack/solid-router";
import { For } from "solid-js";

export interface LegalSection {
  title: string;
  content: string;
}

export function LegalPage(props: {
  icon: JSX.Element;
  title: string;
  description: string;
  sections: readonly LegalSection[];
}) {
  return (
    <article class="mx-auto w-full max-w-[76ch] px-4 py-7 sm:px-6 md:py-9">
      <header class="pb-5">
        <div class="flex items-center gap-3">
          <div
            aria-hidden="true"
            class="flex size-9 shrink-0 items-center justify-center rounded-xl border border-primary/10 bg-primary/5 text-primary"
          >
            {props.icon}
          </div>
          <h1 class="text-3xl font-bold tracking-tight sm:text-4xl">
            {props.title}
          </h1>
        </div>
        <p class="mt-2 leading-relaxed text-muted-foreground">
          {props.description}
        </p>
      </header>

      <div class="divide-y divide-border border-y border-border">
        <For each={props.sections}>
          {(section) => (
            <section class="py-5 sm:py-6">
              <h2 class="text-lg font-semibold tracking-tight">
                {section.title}
              </h2>
              <p class="mt-2 leading-relaxed text-muted-foreground">
                {section.content}
              </p>
            </section>
          )}
        </For>
      </div>

      <Link
        to="/contact"
        class="mt-6 inline-block text-sm font-medium underline underline-offset-4"
      >
        Falar com o Univents
      </Link>
    </article>
  );
}
