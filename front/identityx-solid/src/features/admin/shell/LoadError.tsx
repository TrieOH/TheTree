import { Button, cn } from "@trieoh/ui-solid";
import { Show, type Component } from "solid-js";
import { Dynamic } from "@solidjs/web";
import CloudOff from "~icons/lucide/cloud-off";
import Lock from "~icons/lucide/lock";
import RefreshCw from "~icons/lucide/refresh-cw";
import SearchX from "~icons/lucide/search-x";
import WifiOff from "~icons/lucide/wifi-off";
import { PanelError, httpMessage, httpStatus } from "./errors";

interface Failure {
  icon: Component<{ class?: string }>;
  title: string;
  reason: string;
  /** Trying again won't change the answer. */
  final?: boolean;
}

export function describeFailure(error: unknown, what: string): Failure {
  const status = httpStatus(error);
  const title = `Could not load ${what}`;
  if (error instanceof PanelError)
    return { icon: CloudOff, title, reason: error.message };
  if (status === 404)
    return {
      icon: SearchX,
      title,
      reason: "It doesn't exist, or you don't have access.",
      final: true,
    };
  if (status === 403)
    return {
      icon: Lock,
      title,
      reason: httpMessage(error) ?? "Your role does not give access to this.",
      final: true,
    };
  if (typeof navigator !== "undefined" && !navigator.onLine)
    return {
      icon: WifiOff,
      title,
      reason: "You seem to be offline.",
    };
  if (status === 429)
    return {
      icon: CloudOff,
      title,
      reason: "Too many requests. Wait a moment.",
    };
  if (status && status < 500)
    return {
      icon: CloudOff,
      title,
      reason: httpMessage(error) ?? "The request was refused.",
    };
  return {
    icon: CloudOff,
    title,
    reason:
      status === 500
        ? "Something went wrong on the server."
        : "The server isn't responding.",
  };
}

/** Only the icon while its container is narrow, then with the label. */
export function RetryButton(props: { onRetry: () => void }) {
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      title="Try again"
      class="w-[var(--control-sm,2rem)] shrink-0 border-transparent bg-transparent px-0 @sm:w-auto @sm:border-border @sm:bg-background @sm:px-3"
      onClick={() => props.onRetry()}
    >
      <RefreshCw class="size-4 @sm:size-3.5" aria-hidden="true" />
      <span class="sr-only @sm:not-sr-only">Try again</span>
    </Button>
  );
}

/**
 * Takes the place of content that failed to load, with the reason and a way out.
 * Always a single compact line in narrow places, like a phone.
 */
export function LoadError(props: {
  /** What is missing, to complete "Could not load …". */
  what: string;
  error: unknown;
  onRetry: () => void;
  /** `card` stands alone, `plain` fills a card, `row` fits menus and forms. */
  variant?: "card" | "plain" | "row";
  class?: string;
}) {
  const failure = () => describeFailure(props.error, props.what);
  const row = () => props.variant === "row";
  return (
    <div
      role="alert"
      class={cn(
        "@container font-body text-foreground",
        (props.variant ?? "card") === "card" &&
          "rounded-2xl border border-border bg-card",
        props.class,
      )}
    >
      <div
        class={cn(
          "flex min-h-12.5 items-center gap-3 py-1.25 pl-3.5 pr-2 @sm:pr-3.5",
          !row() &&
            "py-3 pl-4 @md:flex-col @md:justify-center @md:px-6 @md:py-10 @md:text-center",
        )}
      >
        <span
          aria-hidden="true"
          class={cn(
            "grid shrink-0 place-items-center text-muted-foreground [&>svg]:size-4.5",
            !row() &&
              "@md:size-11 @md:rounded-xl @md:border @md:border-border @md:bg-background @md:[&>svg]:size-5",
          )}
        >
          <Dynamic component={failure().icon} />
        </span>
        <div class={cn("min-w-0 flex-1", !row() && "@md:mb-1 @md:max-w-sm")}>
          <p
            class={cn(
              "text-[13px] leading-snug font-medium",
              !row() && "@md:font-heading @md:text-sm @md:font-semibold",
            )}
          >
            {failure().title}
          </p>
          <p class="mt-0.5 text-xs leading-snug text-muted-foreground">
            {failure().reason}
          </p>
        </div>
        <Show when={!failure().final}>
          <RetryButton onRetry={props.onRetry} />
        </Show>
      </div>
    </div>
  );
}
