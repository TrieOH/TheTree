import type { JSX } from "@solidjs/web";
import { dynamicComponent, For, Show } from "solid-js";
import Bell from "~icons/lucide/bell";
import Check from "~icons/lucide/check";
import CheckCheck from "~icons/lucide/check-check";
import ChevronLeft from "~icons/lucide/chevron-left";
import ChevronRight from "~icons/lucide/chevron-right";
import { Button } from "./button";
import { Popover } from "./popover";
import { Skeleton } from "./skeleton";
import { cn } from "./lib/cn";

export interface NotificationInboxItem {
  id: string;
  icon?: (props: { class?: string }) => JSX.Element;
  title: string;
  /** What it is about, like the name of a wallet. */
  summary?: string;
  /** ISO date, for machines. */
  date: string;
  /** The same date, for people. */
  dateText: string;
  unread: boolean;
  /** What can be done about it, like small Accept and Decline buttons. */
  actions?: (close: () => void) => JSX.Element;
}

const portuguese = {
  title: "Notificações",
  /** Name of the button that opens it, while something is unread. */
  unread: (count: number) => `Notificações (${count} não lidas)`,
  count: (count: number) => (count === 1 ? "1 nova" : `${count} novas`),
  markAll: "Marcar todas como lidas",
  markOne: "Marcar como lida",
  error: "Não foi possível carregar as notificações.",
  retry: "Tentar novamente",
  emptyTitle: "Tudo em dia",
  emptyDescription: "Avisos e convites aparecem aqui.",
  previous: "Anterior",
  next: "Próxima",
};
export type NotificationInboxLabels = typeof portuguese;

export interface NotificationInboxProps {
  items?: readonly NotificationInboxItem[];
  /** Of all of them, not only the ones on this page. */
  unreadCount: number;
  loading?: boolean;
  error?: boolean;
  onRetry?: () => void;
  /** Takes the place of the error line, for apps that say what went wrong. */
  renderError?: () => JSX.Element;
  /** Runs each time it opens, to look for new ones. */
  onOpen?: () => void;
  /** Something is being saved: nothing else can be pressed. */
  busy?: boolean;
  onMarkRead: (id: string) => void;
  onMarkAllRead: () => void;
  /** Leave both out when there is a single page. */
  onPrevious?: () => void;
  onNext?: () => void;
  /** Portuguese when left out. */
  labels?: Partial<NotificationInboxLabels>;
  class?: string;
  /** For the bell. */
  triggerClass?: string;
}

/** A bell with what happened since the last visit. */
export function NotificationInbox(props: NotificationInboxProps) {
  const label = <K extends keyof NotificationInboxLabels>(key: K) =>
    (props.labels?.[key] ?? portuguese[key]) as NotificationInboxLabels[K];
  return (
    <Popover
      align="end"
      ariaLabel={label("title")}
      width={368}
      onOpenChange={(open) => {
        if (open) props.onOpen?.();
      }}
      class={cn("overflow-hidden p-0 text-sm", props.class)}
      trigger={(trigger) => (
        <Button
          {...trigger}
          variant="ghost"
          size="icon"
          aria-label={
            props.unreadCount > 0
              ? label("unread")(props.unreadCount)
              : label("title")
          }
          title={label("title")}
          class={cn(
            "relative rounded-full text-muted-foreground",
            props.triggerClass,
          )}
        >
          <Bell class="size-4" aria-hidden="true" />
          <Show when={props.unreadCount > 0}>
            <span
              aria-hidden="true"
              class="absolute top-0.5 right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] leading-none font-semibold text-destructive-foreground tabular-nums ring-2 ring-card"
            >
              {props.unreadCount > 9 ? "9+" : props.unreadCount}
            </span>
          </Show>
        </Button>
      )}
    >
      {(close) => (
        <div class="flex flex-col">
          <div class="flex items-center justify-between gap-2 border-b border-border px-4 py-2.5">
            <div class="flex items-center gap-2">
              <h2 class="font-heading text-sm font-semibold tracking-tight">
                {label("title")}
              </h2>
              <Show when={props.unreadCount > 0}>
                <span class="rounded-md bg-accent/15 px-1.5 py-0.5 text-[11px] font-medium whitespace-nowrap text-accent tabular-nums">
                  {label("count")(props.unreadCount)}
                </span>
              </Show>
            </div>
            <Button
              variant="ghost"
              size="sm"
              class="px-2 text-xs"
              disabled={props.busy || props.unreadCount === 0}
              onClick={() => props.onMarkAllRead()}
            >
              <CheckCheck class="size-3.5" aria-hidden="true" />
              {label("markAll")}
            </Button>
          </div>
          <Show when={props.error}>
            <Show
              when={props.renderError}
              fallback={
                <div class="flex items-center justify-between gap-3 px-4 py-3">
                  <p role="alert" class="text-[13px] text-muted-foreground">
                    {label("error")}
                  </p>
                  <Show when={props.onRetry}>
                    <Button
                      size="sm"
                      variant="outline"
                      class="h-7 shrink-0 px-3 text-xs"
                      onClick={() => props.onRetry?.()}
                    >
                      {label("retry")}
                    </Button>
                  </Show>
                </div>
              }
            >
              {(render) => <>{render()()}</>}
            </Show>
          </Show>
          <Show when={props.loading}>
            <div class="space-y-3 p-4">
              <Skeleton class="h-10 w-full" />
              <Skeleton class="h-10 w-full" />
              <Skeleton class="h-10 w-full" />
            </div>
          </Show>
          <Show when={props.items}>
            <div class="max-h-[min(24rem,60dvh)] divide-y divide-border overflow-y-auto">
              <For
                each={props.items}
                keyed={(item) => item.id}
                fallback={
                  <div class="flex flex-col items-center gap-3 px-4 py-10 text-center">
                    <span class="grid size-10 place-items-center rounded-full bg-muted text-muted-foreground">
                      <Bell class="size-4.5" aria-hidden="true" />
                    </span>
                    <div class="space-y-0.5">
                      <p class="text-[13px] font-medium">
                        {label("emptyTitle")}
                      </p>
                      <p class="text-xs text-muted-foreground">
                        {label("emptyDescription")}
                      </p>
                    </div>
                  </div>
                }
              >
                {(item) => (
                  <Item
                    item={item()}
                    busy={props.busy}
                    markLabel={label("markOne")}
                    onMarkRead={() => props.onMarkRead(item().id)}
                    close={close}
                  />
                )}
              </For>
            </div>
          </Show>
          <Show when={props.onPrevious || props.onNext}>
            <div class="flex items-center justify-between border-t border-border bg-background/30 px-3 py-2">
              <Button
                size="sm"
                variant="ghost"
                class="px-2 text-xs"
                disabled={!props.onPrevious}
                onClick={() => props.onPrevious?.()}
              >
                <ChevronLeft class="size-3.5" aria-hidden="true" />
                {label("previous")}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                class="px-2 text-xs"
                disabled={!props.onNext}
                onClick={() => props.onNext?.()}
              >
                {label("next")}
                <ChevronRight class="size-3.5" aria-hidden="true" />
              </Button>
            </div>
          </Show>
        </div>
      )}
    </Popover>
  );
}

function Item(props: {
  item: NotificationInboxItem;
  busy?: boolean;
  markLabel: string;
  onMarkRead: () => void;
  close: () => void;
}) {
  const Icon = dynamicComponent(() => props.item.icon ?? Bell);
  return (
    <article
      class={cn(
        "flex items-start gap-3 px-4 py-3 transition-colors",
        props.item.unread && "bg-accent/5",
      )}
    >
      <span
        aria-hidden="true"
        class={cn(
          "grid size-8 shrink-0 place-items-center rounded-full",
          props.item.unread
            ? "bg-accent/15 text-accent"
            : "bg-muted text-muted-foreground",
        )}
      >
        <Icon class="size-3.5" />
      </span>
      <div class="min-w-0 flex-1">
        <div class="flex min-h-6 items-center justify-between gap-2">
          <p
            title={props.item.title}
            class={cn(
              "truncate text-[13px]",
              props.item.unread
                ? "font-semibold text-foreground"
                : "font-medium text-muted-foreground",
            )}
          >
            {props.item.title}
          </p>
          <Show when={props.item.unread}>
            <Button
              size="icon"
              variant="ghost"
              title={props.markLabel}
              aria-label={props.markLabel}
              class="touch-target -mr-1 size-6 shrink-0 text-muted-foreground"
              disabled={props.busy}
              onClick={props.onMarkRead}
            >
              <Check class="size-3.5" aria-hidden="true" />
            </Button>
          </Show>
        </div>
        <Show when={props.item.summary}>
          <p class="text-xs leading-relaxed wrap-break-word text-foreground/80">
            {props.item.summary}
          </p>
        </Show>
        <time
          datetime={props.item.date}
          class="mt-0.5 block text-[11px] text-muted-foreground"
        >
          {props.item.dateText}
        </time>
        <Show when={props.item.actions}>
          {(actions) => (
            <div class="mt-2.5 flex items-center gap-2 empty:hidden">
              {actions()(props.close)}
            </div>
          )}
        </Show>
      </div>
    </article>
  );
}
