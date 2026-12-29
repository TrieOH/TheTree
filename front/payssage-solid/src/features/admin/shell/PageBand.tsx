import { CopyButton } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { Show, type ParentProps } from "solid-js";
import { Engraving } from "@/features/wallets/ui/Engraving";
import { shortId } from "@/shared/lib/text";
import { pageWidth } from "./AdminPage";

/** Titled band at the top of a page about one thing: a wallet or the account. */
export function PageBand(
  props: ParentProps<{
    title: string;
    id: string;
    /** For the copy button, like "Copiar ID da carteira". */
    copyLabel: string;
    mark?: JSX.Element;
    badge?: JSX.Element;
    /** Whose drawing goes behind it. */
    art: { id: string; sandbox: boolean };
    /** Above the title, to go back to where the others are. */
    back?: JSX.Element;
    /** Next to the ID. */
    actions?: JSX.Element;
    /** The parts of the page, at the bottom of the band. */
    tabs?: JSX.Element;
  }>,
) {
  return (
    <section class="relative isolate overflow-hidden border-b border-border bg-card">
      <Engraving
        {...props.art}
        class="inset-y-0 right-0 h-full w-3/5 opacity-60 mask-l-from-20% mask-l-to-95% max-sm:w-full max-sm:opacity-35"
      />
      <div
        class={
          pageWidth +
          " flex flex-wrap items-center gap-x-4 gap-y-4 py-5 sm:py-7"
        }
      >
        {props.mark}
        <div class="min-w-0 flex-1 space-y-2">
          {props.back}
          <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5">
            <h1
              title={props.title}
              class="min-w-0 truncate font-heading text-2xl leading-tight font-[610] tracking-[-0.04em] sm:text-[28px]"
            >
              {props.title}
            </h1>
            {props.badge}
          </div>
          <div class="flex flex-wrap items-center gap-x-5 gap-y-1.5 text-[13px] text-muted-foreground">
            {props.children}
          </div>
        </div>
        <div class="flex flex-wrap items-center gap-2 max-sm:basis-full">
          {props.actions}
          <div class="inline-flex items-center gap-1 rounded-md border border-border bg-card/85 py-1 pr-1 pl-3 font-mono text-xs text-muted-foreground">
            <span title={props.id}>ID {shortId(props.id)}</span>
            <CopyButton
              size="sm"
              class="size-6 pointer-coarse:size-8"
              text={props.id}
              label={props.copyLabel}
            />
          </div>
        </div>
      </div>
      <Show when={props.tabs}>
        {/* The band already ends in a line. */}
        <div class={pageWidth + " [&_[role=tablist]]:shadow-none"}>
          {props.tabs}
        </div>
      </Show>
    </section>
  );
}
