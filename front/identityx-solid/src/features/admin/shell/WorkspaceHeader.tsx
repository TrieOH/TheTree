import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import type { JSX } from "@solidjs/web";
import { Avatar, cn, CopyButton, toast } from "@trieoh/ui-solid";
import { createMemo, Show } from "solid-js";
import { Contour } from "@/features/admin/directory/DirectoryCard";
import { artwork } from "@/features/profiles/model/artwork";

/** Classes for the underlined tabs that sit right below a `WorkspaceHeader`. */
export const workspaceTabs = {
  listClass:
    "bg-card px-4 sm:px-7 xl:px-[max(2.5rem,calc(50%_-_41.25rem))] [&>button]:min-h-11 [&>button]:rounded-t-md [&>button[aria-selected=true]]:bg-accent/8 [&>button:hover]:bg-accent/12 [&>button>span:last-child]:rounded-md max-sm:[&>button]:flex-1 max-sm:[&>button]:justify-center max-sm:[&>button]:gap-1.5 max-sm:[&>button]:px-1",
  panelClass: "mx-auto w-full min-w-0 max-w-350 px-4 sm:px-7 xl:px-10",
};

/** Titled band at the top of a workspace: the personal one or an organization. */
export function WorkspaceHeader(props: {
  id: string;
  /** What the ID belongs to, for the copy button and its messages. */
  idLabel: string;
  name: string;
  handle?: string | null;
  image?: string | null;
  /** Link above the title. */
  back?: JSX.Element;
  /** Small facts under the title. */
  children: JSX.Element;
  /** Control on the right. */
  action?: JSX.Element;
}) {
  const pattern = createMemo(() => artwork(props.id));
  return (
    <section
      class="ix-org-header relative isolate overflow-hidden bg-card"
      style={{ "--hue": pattern().hue }}
    >
      <Contour path={pattern().d} />
      <div class="mx-auto w-full min-w-0 max-w-350 px-4 py-4 sm:px-7 xl:px-10">
        <Show when={props.back}>
          <div class="mb-4">{props.back}</div>
        </Show>
        <div
          class={cn(
            "grid min-w-0 grid-cols-[auto_minmax(0,1fr)] items-center gap-x-3 sm:flex sm:gap-4",
            props.action && "grid-cols-[auto_minmax(0,1fr)_auto]",
          )}
        >
          <Avatar
            name={props.name.replace(/^@/, "")}
            src={resolveStorageUrl(props.image) || undefined}
            class="ix-monogram row-span-2 size-12 shrink-0 rounded-xl font-heading text-lg tracking-tight sm:size-14 sm:text-xl"
          />
          <div class="contents min-w-0 flex-1 gap-y-1 sm:grid sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-x-4">
            <div class="flex min-w-0 items-center gap-2.5">
              <h1
                class="truncate font-heading text-2xl font-[610] leading-tight tracking-[-0.04em] sm:text-[28px]"
                title={props.name}
              >
                {props.name}
              </h1>
              <Show when={props.handle}>
                {(handle) => (
                  <span
                    title={handle()}
                    class="max-w-[45%] shrink-0 truncate font-mono text-xs text-muted-foreground"
                  >
                    @{handle()}
                  </span>
                )}
              </Show>
            </div>
            <div class="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-muted-foreground max-sm:col-span-full max-sm:row-start-3 max-sm:mt-3 max-sm:justify-between max-sm:border-t max-sm:border-border max-sm:pt-3">
              {props.children}
            </div>
            <div class="col-start-2 inline-flex min-w-0 items-center gap-1 font-mono text-xs text-muted-foreground max-sm:row-start-2 sm:row-span-2 sm:row-start-1 sm:self-center sm:rounded-md sm:border sm:border-border sm:bg-card/80 sm:py-1 sm:pr-1 sm:pl-3">
              <span class="max-w-36 truncate" title={props.id}>
                ID{" "}
                {props.id.length > 14
                  ? `${props.id.slice(0, 8)}…${props.id.slice(-4)}`
                  : props.id}
              </span>
              <CopyButton
                size="sm"
                class="size-6 pointer-coarse:size-9"
                text={props.id}
                label={`Copy ${props.idLabel} ID`}
                copiedLabel="Copied"
                onCopied={() => toast.success("ID copied")}
                onError={() => toast.error("Could not copy the ID.")}
              />
            </div>
          </div>
          <Show when={props.action}>
            <div class="max-sm:col-start-3 max-sm:row-span-2 max-sm:row-start-1">
              {props.action}
            </div>
          </Show>
        </div>
      </div>
    </section>
  );
}
