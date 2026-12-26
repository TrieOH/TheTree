import type { JSX } from "@solidjs/web";
import { cn } from "@trieoh/ui-solid";
import { createMemo, Show, type ParentProps } from "solid-js";
import { Contour } from "@/features/admin/directory/DirectoryCard";
import { artwork } from "@/features/profiles/model/artwork";
import { TopBar } from "./TopBar";

/** A page anyone can open: the top bar, a titled band, and the content under it. */
export function PublicPage(
  props: ParentProps<{
    /** Workspace the person came from, kept in the account menu. */
    organizationId?: string;
    /** Picks the band's colour and lines. */
    seed: string;
    icon: JSX.Element;
    title: string;
    /** Small note beside the title, like a version. */
    meta?: JSX.Element;
    description?: JSX.Element;
    /** Control on the right of the title. */
    action?: JSX.Element;
    /** As wide as the workspace, for a grid of cards. */
    wide?: boolean;
  }>,
) {
  const pattern = createMemo(() => artwork(props.seed));
  const width = () =>
    cn(
      "mx-auto w-full px-4 sm:px-7",
      props.wide ? "max-w-350 xl:px-10" : "max-w-5xl",
    );
  return (
    <main
      id="main-content"
      class="ix ix-admin min-h-svh bg-background font-body text-foreground"
    >
      <TopBar
        organizationId={props.organizationId}
        parentId={props.organizationId}
        title={props.title}
      />
      <header
        class="ix-org-header relative isolate overflow-hidden border-b border-border bg-card"
        style={{ "--hue": pattern().hue }}
      >
        <Contour path={pattern().d} />
        <div
          class={cn(
            width(),
            "grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 py-4 sm:gap-x-4 sm:py-5",
          )}
        >
          <span
            aria-hidden="true"
            class="ix-monogram grid size-12 place-items-center rounded-xl border sm:row-span-2 sm:size-14 [&>svg]:size-5.5 sm:[&>svg]:size-6"
          >
            {props.icon}
          </span>
          <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
            <h1 class="font-heading text-2xl leading-tight font-[610] tracking-[-0.04em] sm:text-[28px]">
              {props.title}
            </h1>
            {props.meta}
          </div>
          <div class="sm:row-span-2">{props.action}</div>
          <Show when={props.description}>
            <div class="text-[13px] leading-relaxed text-muted-foreground max-sm:col-span-full max-sm:mt-3 sm:col-start-2 sm:row-start-2">
              {props.description}
            </div>
          </Show>
        </div>
      </header>
      <div class={cn(width(), "py-5 sm:py-6")}>
        {props.children}
      </div>
    </main>
  );
}
