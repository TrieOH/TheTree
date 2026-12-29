import { PageHeader } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { Show, type ParentProps } from "solid-js";

/** Same gutters for the header, the bands and every page, so their edges meet. */
export const pageWidth =
  "mx-auto w-full min-w-0 max-w-350 px-4 sm:px-7 xl:px-10";

/** A page with a plain title. One about a single thing starts with a `PageBand`. */
export function AdminPage(
  props: ParentProps<{
    title: string;
    count?: number;
    badge?: JSX.Element;
    description?: string;
  }>,
) {
  return (
    <div class={pageWidth + " py-6 sm:py-8"}>
      <PageHeader
        class="mb-5 space-y-1 [&>div]:items-center [&>p]:text-sm [&_h1]:tracking-[-0.04em]"
        title={
          <span class="flex items-center gap-3">
            {props.title}
            <Show when={props.count}>
              <span class="rounded-md border border-border bg-foreground/4 px-2 py-0.5 font-body text-xs font-medium tracking-normal text-muted-foreground tabular-nums">
                {props.count}
              </span>
            </Show>
            {props.badge}
          </span>
        }
        description={props.description}
      />
      {props.children}
    </div>
  );
}
