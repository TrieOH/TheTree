import { CopyButton } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { Show, type ParentProps } from "solid-js";
import { Engraving } from "@/features/wallets/ui/Engraving";
import { shortId } from "@/shared/lib/text";

/** Shared gutters for the workspace header, page header, and content. */
export const pageWidth =
  "mx-auto w-full min-w-0 max-w-350 px-4 sm:px-7 xl:px-10";

/** The page header, with optional details and actions. */
export function PageBand(
  props: ParentProps<{
    title: string;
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
  }> &
    ({ id: string; copyLabel: string } | { id?: undefined; copyLabel?: undefined }),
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
          (props.tabs ? " pt-5 pb-3 sm:pt-6 sm:pb-3.5" : " py-5 sm:py-6")
        }
      >
        <Show when={props.back}>
          <div class="mb-3">{props.back}</div>
        </Show>
        <div class="flex flex-wrap items-center gap-x-4 gap-y-4">
          {props.mark}
          <div class="min-w-0 flex-1 space-y-1">
            <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5">
              <h1
                title={props.title}
                class="min-w-0 truncate font-heading text-2xl leading-tight font-[610] tracking-[-0.04em] sm:text-[28px]"
              >
                {props.title}
              </h1>
              {props.badge}
            </div>
            <Show when={props.children}>
              <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-[13px] text-muted-foreground">
                {props.children}
              </div>
            </Show>
          </div>
          <Show when={props.actions || props.id}>
            <div class="flex flex-wrap items-center gap-2 max-sm:basis-full">
              {props.actions}
              <Show when={props.id}>
                {(id) => (
                  <div class="inline-flex items-center gap-1 rounded-md border border-border bg-card/85 py-1 pr-1 pl-3 font-mono text-xs text-muted-foreground">
                    <span title={id()}>ID {shortId(id())}</span>
                    <CopyButton
                      size="sm"
                      class="size-6 pointer-coarse:size-8"
                      text={id()}
                      label={props.copyLabel}
                    />
                  </div>
                )}
              </Show>
            </div>
          </Show>
        </div>
      </div>
      <Show when={props.tabs}>
        {/* The band already ends in a line. */}
        <div class={pageWidth + " **:[[role=tablist]]:shadow-none"}>
          {props.tabs}
        </div>
      </Show>
    </section>
  );
}
