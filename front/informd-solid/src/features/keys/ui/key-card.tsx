import { Button, cn } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import Key from "~icons/lucide/key";
import KeyRound from "~icons/lucide/key-round";
import ShieldOff from "~icons/lucide/shield-off";
import { timeAgo } from "@/shared/lib/helpers/date-utils";
import type { ApiKeyI } from "../model";

interface PropsI {
  data: ApiKeyI;
  onRevoke?: (apiKey: ApiKeyI | null) => void;
}

export function APIKeyCard(props: PropsI) {
  const isRevoked = () => !!props.data.revoked_at;

  return (
    <div
      class={cn(
        "bg-card rounded-sm w-full cursor-default",
        "ring-1 ring-foreground/10 shadow-xs",
        "flex items-center gap-3 px-4 py-3",
        "hover:ring-foreground/20 duration-150",
        isRevoked() && "opacity-60",
      )}
    >
      {/* Icon */}
      <div class="shrink-0 size-9 rounded-full bg-muted ring-1 ring-foreground/10 flex items-center justify-center">
        <Show when={isRevoked()} fallback={<Key class="size-4 text-muted-foreground" />}>
          <KeyRound class="size-4 text-muted-foreground" />
        </Show>
      </div>

      {/* Info */}
      <div class="flex-1 min-w-0">
        <div class="flex items-center gap-2 flex-wrap">
          <span class="text-sm font-semibold truncate">{props.data.name}</span>
          <span class="inline-flex items-center gap-1 text-xs font-mono text-muted-foreground bg-muted px-1.5 py-0.5 rounded-sm">
            {props.data.prefix}…
          </span>
          <Show when={isRevoked()}>
            <span class="inline-flex items-center gap-1 text-xs font-medium px-1.5 py-0.5 rounded-sm text-destructive bg-destructive/10">
              Revoked
            </span>
          </Show>
        </div>
        <p class="text-xs text-muted-foreground mt-0.5">
          {props.data.revoked_at
            ? `Revoked ${timeAgo(props.data.revoked_at)}`
            : `Created ${timeAgo(props.data.created_at)}`}
        </p>
      </div>

      {/* Revoke button */}
      <Show when={!isRevoked()}>
        <Button
          variant="ghost"
          size="icon"
          class={cn(
            "shrink-0 text-muted-foreground",
            "hover:text-destructive hover:bg-destructive/10",
            "duration-150 cursor-pointer outline-0",
          )}
          onClick={() => props.onRevoke?.(props.data)}
          title="Revoke API key"
          aria-label="Revoke API key"
        >
          <ShieldOff class="size-4" />
        </Button>
      </Show>
    </div>
  );
}
