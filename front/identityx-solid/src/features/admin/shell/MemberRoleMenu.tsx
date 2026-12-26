import { dynamic } from "@solidjs/web";
import { For, Show } from "solid-js";
import { Badge, Button, Popover } from "@trieoh/ui-solid";
import type { ProjectRole } from "@trieoh/identityx-api/schemas";
import ChevronDown from "~icons/lucide/chevron-down";
import Crown from "~icons/lucide/crown";
import Shield from "~icons/lucide/shield";
import User from "~icons/lucide/user";
import type { MemberItem } from "./member-permissions";

const roles = {
  owner: { icon: Crown, variant: "accent" },
  admin: { icon: Shield, variant: "warning" },
  member: { icon: User, variant: "muted" },
} as const;

const memberOptions = [
  { value: "member", label: "Member" },
  { value: "admin", label: "Admin" },
] as const;
const ownerOptions = [...memberOptions, { value: "owner", label: "Owner" }] as const;

function RoleIcon(props: { role: ProjectRole }) {
  const Icon = dynamic(() => roles[props.role].icon);
  return <Icon class="size-3" aria-hidden="true" />;
}

export function MemberRoleMenu(props: {
  item: MemberItem;
  canManage: boolean;
  actorRole?: ProjectRole;
  transferTo?: string;
  busy: boolean;
  onRole: (role: ProjectRole) => void;
  onTransfer: (id: string) => void;
}) {
  const options = () => {
    if (!props.canManage) return [];
    return props.actorRole === "owner" ? ownerOptions : memberOptions;
  };

  return (
    <div class="flex flex-wrap items-center gap-1.5">
      <Show
        when={props.canManage || props.transferTo}
        fallback={
          <Badge
            variant={roles[props.item.role].variant}
            shape="soft"
            class="gap-1.5 capitalize"
          >
            <RoleIcon role={props.item.role} />
            {props.item.role}
          </Badge>
        }
      >
        <Popover
          align="end"
          width={176}
          ariaLabel={"Change role for " + (props.item.email ?? props.item.actor_id)}
          class="p-1 font-body text-xs"
          trigger={(trigger) => (
            <Button
              {...trigger}
              variant="outline"
              size="sm"
              shape="pill"
              disabled={props.busy}
              class="h-6.5 gap-1.5 bg-muted/70 px-2.5 text-xs capitalize pointer-coarse:h-9"
            >
              <RoleIcon role={props.item.role} />
              {props.item.role}
              <ChevronDown
                class="size-3 text-muted-foreground"
                aria-hidden="true"
              />
            </Button>
          )}
        >
          {(close) => (
            <div class="flex flex-col gap-0.5">
              <For each={options()}>
                {(opt) => (
                  <Button
                    variant="ghost"
                    size="sm"
                    class="justify-between px-2.5 text-xs font-normal capitalize"
                    onClick={() => {
                      close();
                      if (opt.value !== props.item.role) props.onRole(opt.value);
                    }}
                  >
                    <span>{opt.label}</span>
                    <Show when={opt.value === props.item.role}>
                      <span class="size-1.5 rounded-full bg-accent" />
                    </Show>
                  </Button>
                )}
              </For>
              <Show when={props.canManage && props.transferTo}>
                <div class="my-0.5 h-px bg-border" />
              </Show>
              <Show when={props.transferTo}>
                {(organizationId) => (
                  <Button
                    variant="ghost"
                    size="sm"
                    class="justify-start px-2.5 text-xs font-normal"
                    onClick={() => {
                      const target = organizationId();
                      close();
                      props.onTransfer(target);
                    }}
                  >
                    Transfer ownership…
                  </Button>
                )}
              </Show>
            </div>
          )}
        </Popover>
      </Show>
      <Show when={"inherited" in props.item && props.item.inherited}>
        <Badge variant="secondary" shape="soft">
          Inherited
        </Badge>
      </Show>
    </div>
  );
}
