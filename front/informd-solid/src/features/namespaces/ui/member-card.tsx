import { dynamic } from "@solidjs/web";
import { NamespaceMemberRole } from "@trieoh/informd-api/schemas";
import { Button, cn } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import Crown from "~icons/lucide/crown";
import Shield from "~icons/lucide/shield";
import User2 from "~icons/lucide/user-round";
import UserMinus from "~icons/lucide/user-minus";
import { timeAgo } from "@/shared/lib/helpers/date-utils";
import type { NamespaceMemberI } from "../model";

interface PropsI {
  data: NamespaceMemberI;
  onRemove?: (member: NamespaceMemberI | null) => void;
}

const roleConfig = {
  [NamespaceMemberRole.owner]: {
    label: "Owner",
    icon: Crown,
    class: "text-amber-500 bg-amber-500/10",
  },
  [NamespaceMemberRole.admin]: {
    label: "Admin",
    icon: Shield,
    class: "text-blue-500 bg-blue-500/10",
  },
  [NamespaceMemberRole.member]: {
    label: "Member",
    icon: User2,
    class: "text-muted-foreground bg-muted",
  },
} as const;

export function MemberCard(props: PropsI) {
  const role = () => roleConfig[props.data.role] ?? roleConfig[NamespaceMemberRole.member];
  const RoleIcon = dynamic(() => role().icon);
  const isOwner = () => props.data.role === NamespaceMemberRole.owner;

  return (
    <div
      class={cn(
        "bg-card rounded-sm w-full cursor-default",
        "ring-1 ring-foreground/10 shadow-xs",
        "flex items-center gap-3 px-4 py-3",
        "hover:ring-foreground/20 duration-150",
      )}
    >
      {/* Avatar */}
      <div class="shrink-0 size-9 rounded-full bg-muted ring-1 ring-foreground/10 flex items-center justify-center">
        <User2 class="size-4 text-muted-foreground" />
      </div>

      {/* Info */}
      <div class="flex-1 min-w-0">
        <div class="flex items-center gap-2 flex-wrap">
          <span class="text-sm font-semibold truncate">{props.data.user_id}</span>
          <span
            class={cn(
              "inline-flex items-center gap-1 text-xs font-medium px-1.5 py-0.5 rounded-sm",
              role().class,
            )}
          >
            <RoleIcon class="size-3" />
            {role().label}
          </span>
        </div>
        <p class="text-xs text-muted-foreground mt-0.5">Added {timeAgo(props.data.added_at)}</p>
      </div>

      {/* Remove button */}
      <Show when={!isOwner()}>
        <Button
          variant="ghost"
          size="icon"
          class={cn(
            "shrink-0 text-muted-foreground",
            "hover:text-destructive hover:bg-destructive/10",
            "duration-150 cursor-pointer outline-0",
          )}
          onClick={() => props.onRemove?.(props.data)}
          title="Remove member"
          aria-label="Remove member"
        >
          <UserMinus class="size-4" />
        </Button>
      </Show>
    </div>
  );
}
