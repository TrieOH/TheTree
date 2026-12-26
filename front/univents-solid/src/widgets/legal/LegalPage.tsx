import type { JSX } from "@solidjs/web";
import { Link } from "@tanstack/solid-router";
import { Link as TextLink, Markdown } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";

export interface LegalSection {
  title: string;
  content: string;
}

/** The published version of a document, as the API returns it. */
export interface PublishedLegalDocument {
  version: string;
  effective_at: string;
  summary: string;
  content: string;
  data_protection_contact?: { name: string; email: string } | null;
}

export function LegalPage(props: {
  icon: JSX.Element;
  title: string;
  description: string;
  /** Shown until the project publishes its own document. */
  sections: readonly LegalSection[];
  document?: PublishedLegalDocument | null;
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
        <Show when={props.document}>
          {(doc) => (
            <div class="mt-4 rounded-xl border border-border bg-muted/30 px-4 py-3 text-sm">
              <p class="font-medium tabular-nums">
                Versão {doc().version} · Vigência:{" "}
                <time datetime={doc().effective_at}>
                  {new Date(doc().effective_at).toLocaleDateString("pt-BR", {
                    dateStyle: "long",
                  })}
                </time>
              </p>
              <Show when={doc().summary}>
                <p class="mt-1 leading-relaxed text-muted-foreground">
                  {doc().summary}
                </p>
              </Show>
            </div>
          )}
        </Show>
      </header>

      <div class="divide-y divide-border border-y border-border">
        <Show
          when={props.document}
          fallback={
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
          }
        >
          {(doc) => (
            <>
              <Markdown
                source={doc().content}
                class="py-5 text-base sm:py-6 [&_:is(h2,h3,h4,h5,h6)]:[font-family:inherit]"
              />
              <Show when={doc().data_protection_contact}>
                {(contact) => (
                  <section class="py-5 sm:py-6">
                    <h2 class="text-lg font-semibold tracking-tight">
                      Contato de proteção de dados
                    </h2>
                    <p class="mt-2 leading-relaxed text-muted-foreground">
                      {contact().name}
                      <br />
                      <TextLink
                        href={`mailto:${contact().email}`}
                        class="break-all text-foreground underline"
                      >
                        {contact().email}
                      </TextLink>
                    </p>
                  </section>
                )}
              </Show>
            </>
          )}
        </Show>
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
