import { Link, useNavigate } from "@tanstack/solid-router";
import type { DropdownMenuItem } from "@trieoh/ui-solid";
import { Button, ContextMenu, DropdownMenu, cn } from "@trieoh/ui-solid";
import Box from "~icons/lucide/box";
import Ellipsis from "~icons/lucide/ellipsis";
import ExternalLink from "~icons/lucide/external-link";
import User2 from "~icons/lucide/user-round";
import { timeAgo } from "@/shared/lib/helpers/date-utils";
import type { NamespaceI } from "../model";

export type NamespaceWithOwnershipI = NamespaceI & { ownership: "owner" | "member" };

interface PropsI {
  data: NamespaceWithOwnershipI;
}

export function NamespaceCard(props: PropsI) {
  const navigate = useNavigate();

  // One item list for both the "..." dropdown and the right-click menu.
  const items = (): DropdownMenuItem[] => [
    {
      id: "forms",
      label: "View Forms",
      icon: <ExternalLink class="size-4" />,
      onSelect: () =>
        void navigate({ to: "/admin/$namespaceID", params: { namespaceID: props.data.id } }),
    },
    { id: "sep", separator: true },
    {
      id: "members",
      label: "View Members",
      icon: <User2 class="size-4" />,
      onSelect: () =>
        void navigate({
          to: "/admin/$namespaceID/members",
          params: { namespaceID: props.data.id },
        }),
    },
  ];

  return (
    <ContextMenu
      items={items()}
      ariaLabel={`${props.data.name} actions`}
      width={224}
      class="relative w-72 max-w-full"
    >
      <Link
        class={cn(
          "block bg-card rounded-sm w-full cursor-pointer",
          "ring-1 ring-foreground/10 shadow-xs",
          "py-4 hover:ring-primary hover:shadow-primary duration-150",
        )}
        to="/admin/$namespaceID"
        params={{ namespaceID: props.data.id }}
      >
        <div class="px-4 space-y-2 flex flex-col">
          <Box class="bg-primary/80 text-primary-foreground p-1.5 rounded-sm size-8" />
          <span class="text-sm font-bold truncate pr-8">{props.data.name}</span>
        </div>
        <hr class="border-muted-foreground/40 mt-2" />
        <div class="flex flex-col gap-1 px-4 mt-2">
          <div class="flex justify-between text-sm">
            <span class="text-muted-foreground">Ownership</span>
            <span>
              {props.data.ownership.charAt(0).toUpperCase() + props.data.ownership.slice(1)}
            </span>
          </div>
          <div class="flex justify-between text-sm">
            <span class="text-muted-foreground">Updated</span>
            <span>{timeAgo(props.data.updated_at)}</span>
          </div>
        </div>
      </Link>

      {/* Sibling of the link (not inside it) so opening the menu never navigates. */}
      <div class="absolute right-4 top-2">
        <DropdownMenu
          items={items()}
          ariaLabel={`${props.data.name} actions`}
          align="end"
          width={224}
          trigger={(trigger) => (
            <Button
              {...trigger}
              variant="ghost"
              size="icon"
              aria-label="Namespace actions"
              class={cn(
                "text-muted-foreground hover:text-foreground/40",
                "duration-150 cursor-pointer outline-0 select-none",
              )}
            >
              <Ellipsis class="size-4" />
            </Button>
          )}
        />
      </div>
    </ContextMenu>
  );
}
