import type { JSX } from "@solidjs/web";
import { Show, type ParentProps } from "solid-js";
import { PageBand, pageWidth } from "./PageBand";

export { pageWidth };

export function AdminPage(
  props: ParentProps<{
    title: string;
    count?: number;
    badge?: JSX.Element;
    description?: string;
    tabs?: JSX.Element;
  }>,
) {
  return (
    <>
      <PageBand
        title={props.title}
        art={{ id: props.title, sandbox: false }}
        tabs={props.tabs}
        badge={
          <>
            <Show when={props.count}>
              <span class="rounded-md border border-border bg-foreground/4 px-2 py-0.5 font-body text-xs font-medium tracking-normal text-muted-foreground tabular-nums">
                {props.count}
              </span>
            </Show>
            {props.badge}
          </>
        }
      >
        <Show when={props.description}>
          {(description) => <p>{description()}</p>}
        </Show>
      </PageBand>
      <div class={pageWidth + " py-4 sm:py-5"}>{props.children}</div>
    </>
  );
}
