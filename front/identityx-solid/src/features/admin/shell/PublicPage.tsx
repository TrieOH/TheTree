import type { JSX } from "@solidjs/web";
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
    title: string;
    /** Small note beside the title, like a version. */
    meta?: JSX.Element;
    description?: JSX.Element;
    /** Control on the right of the band, like a search. */
    aside?: JSX.Element;
  }>,
) {
  const pattern = createMemo(() => artwork(props.seed));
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
        <div class="absolute inset-y-0 right-0 -z-10 w-2/3 opacity-70 sm:w-1/2">
          <Contour path={pattern().d} />
        </div>
        <div class="mx-auto flex w-full max-w-5xl flex-col gap-5 px-4 py-6 sm:flex-row sm:items-end sm:justify-between sm:px-7 sm:py-8">
          <div class="min-w-0 max-w-xl space-y-1.5">
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
              <h1 class="font-heading text-2xl leading-tight font-[610] tracking-[-0.04em] sm:text-[28px]">
                {props.title}
              </h1>
              {props.meta}
            </div>
            <Show when={props.description}>
              <p class="text-[13px] leading-relaxed text-muted-foreground">
                {props.description}
              </p>
            </Show>
          </div>
          <Show when={props.aside}>
            <div class="w-full shrink-0 sm:w-72">{props.aside}</div>
          </Show>
        </div>
      </header>
      <div class="mx-auto w-full max-w-5xl px-4 py-7 sm:px-7">
        {props.children}
      </div>
    </main>
  );
}
