import { useQuery } from "@trieoh/front-core-solid";
import type {
  OrganizationMember,
  ProjectMember,
} from "@trieoh/identityx-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import {
  Avatar,
  Badge,
  Button,
  Card,
  Combobox,
  CopyButton,
  toast,
} from "@trieoh/ui-solid";
import { createMemo, createSignal, Show } from "solid-js";
import {
  directoryCardLayout,
  directoryCardFooter,
  NewEntryCard,
} from "../directory/DirectoryCard";
import { DirectoryEmptyState } from "../directory/DirectoryEmptyState";
import Users from "~icons/lucide/users";
import Crown from "~icons/lucide/crown";
import Shield from "~icons/lucide/shield";
import User from "~icons/lucide/user";
import Trash2 from "~icons/lucide/trash-2";
import { RemoveMemberDialog } from "./RemoveMemberDialog";
import {
  actorProfilesQueryOptions,
  profileDisplayName,
} from "@/features/profiles/api";
import { Records, date } from "./Records";

type MemberItem = ProjectMember | OrganizationMember;

const roleFilterOptions = [
  { value: "", label: "All roles" },
  { value: "owner", label: "Owner" },
  { value: "admin", label: "Admin" },
  { value: "member", label: "Member" },
];

function roleVariant(role: string) {
  switch (role.toLowerCase()) {
    case "owner":
      return "accent" as const;
    case "admin":
      return "warning" as const;
    default:
      return "muted" as const;
  }
}

function RoleIcon(props: { role: string }) {
  const lower = () => props.role.toLowerCase();
  return (
    <Show
      when={lower() === "owner"}
      fallback={
        <Show
          when={lower() === "admin"}
          fallback={<User class="size-3" aria-hidden="true" />}
        >
          <Shield class="size-3" aria-hidden="true" />
        </Show>
      }
    >
      <Crown class="size-3" aria-hidden="true" />
    </Show>
  );
}

export function Members(props: {
  organization?: boolean;
  organizationId?: string;
  projectId?: string;
  data: MemberItem[];
  hideHeading?: boolean;
  onAdd?: () => void;
}) {
  const { auth } = useAuth();
  const [roleFilter, setRoleFilter] = createSignal("");
  const [removing, setRemoving] = createSignal<MemberItem>();
  const isInherited = (item: MemberItem) =>
    "inherited" in item && Boolean(item.inherited);
  const canRemove = (item: MemberItem) =>
    Boolean(props.projectId || props.organizationId) &&
    !isInherited(item) &&
    item.actor_id !== currentActorId() &&
    item.role.toLowerCase() !== "owner";

  const currentActorId = () => auth.profile()?.id;

  const filteredData = createMemo(() => {
    const role = roleFilter();
    if (!role) return props.data;
    return props.data.filter((item) => item.role.toLowerCase() === role);
  });

  const profilesQuery = useQuery(() =>
    actorProfilesQueryOptions(props.data.map((m) => m.actor_id)),
  );

  const profileOf = (actorId: string) => profilesQuery().data?.[actorId];
  const nameOf = (item: MemberItem) =>
    profileDisplayName(profileOf(item.actor_id));
  const handleOf = (item: MemberItem) => profileOf(item.actor_id)?.handle;

  const memberCell = (item: MemberItem) => {
    const profile = () => profileOf(item.actor_id);
    const displayName = () => nameOf(item);
    const handle = () => profile()?.handle;
    const isMe = () => currentActorId() === item.actor_id;
    const shortId = () =>
      item.actor_id.length > 14
        ? item.actor_id.slice(0, 8) + "…" + item.actor_id.slice(-4)
        : item.actor_id;

    return (
      <div class="flex min-w-0 items-center gap-3">
        <Avatar
          size="md"
          shape="pill"
          name={displayName() || item.actor_id}
          src={profile()?.pfp_url || undefined}
          class="size-9 border-accent/20 bg-accent/10 text-accent"
        />
        <div class="min-w-0 flex-1">
          <Show
            when={displayName()}
            fallback={
              <div class="flex items-center gap-1.5">
                <span
                  class="max-w-[30vw] truncate font-mono text-xs text-foreground"
                  title={item.actor_id}
                >
                  {item.actor_id}
                </span>
                <Show when={isMe()}>
                  <Badge variant="outline" shape="soft">
                    you
                  </Badge>
                </Show>
                <CopyButton
                  size="sm"
                  text={item.actor_id}
                  label="Copy actor ID"
                  copiedLabel="Copied"
                  onCopied={() => toast.success("Actor ID copied")}
                />
              </div>
            }
          >
            {(label) => (
              <>
                <div class="flex items-center gap-2">
                  <span class="truncate font-medium text-foreground">
                    {label()}
                  </span>
                  <Show when={isMe()}>
                    <Badge variant="outline" shape="soft">
                      you
                    </Badge>
                  </Show>
                  <Show when={handle() && handle() !== label()}>
                    <span class="truncate text-xs text-muted-foreground">
                      @{handle()}
                    </span>
                  </Show>
                </div>
                <div class="flex items-center gap-1 font-mono text-[11px] text-muted-foreground">
                  <span title={item.actor_id}>{shortId()}</span>
                  <CopyButton
                    size="sm"
                    class="size-6"
                    text={item.actor_id}
                    label="Copy actor ID"
                    copiedLabel="Copied"
                    onCopied={() => toast.success("Actor ID copied")}
                  />
                </div>
              </>
            )}
          </Show>
        </div>
      </div>
    );
  };

  const roleCell = (item: MemberItem) => (
    <div class="flex flex-wrap items-center gap-1.5">
      <Badge
        variant={roleVariant(item.role)}
        shape="soft"
        class="gap-1.5 capitalize"
      >
        <RoleIcon role={item.role} />
        {item.role}
      </Badge>
      <Show when={isInherited(item)}>
        <Badge variant="secondary" shape="soft">
          Inherited
        </Badge>
      </Show>
    </div>
  );

  return (
    <>
    <Records<MemberItem>
      title={props.organization ? "Organization members" : "Members"}
      hideHeading={props.hideHeading}
      createAction={
        !props.organization && props.onAdd
          ? { label: "Add member", onClick: props.onAdd }
          : undefined
      }
      data={filteredData()}
      grid={
        props.onAdd && props.organization
          ? {
              leading: () => (
                <NewEntryCard kind="member" onClick={() => props.onAdd?.()} />
              ),
              empty: (clearSearch) => (
                <DirectoryEmptyState
                  icon={<Users class="size-6 text-accent" />}
                  title="No members yet"
                  description="Add someone to this organization."
                  plural="members"
                  actionLabel="Add member"
                  create={() => props.onAdd?.()}
                  clearLabel={roleFilter() ? "Clear filters" : "Clear search"}
                  clear={
                    props.data.length
                      ? () => {
                          clearSearch();
                          setRoleFilter("");
                        }
                      : undefined
                  }
                />
              ),
              card: (item) => (
                <Card class={directoryCardLayout}>
                  <div class="grid min-w-0 items-center px-4 py-2">
                    {memberCell(item)}
                  </div>
                  <div class={directoryCardFooter + " flex-wrap"}>
                    {roleCell(item)}
                    <div class="flex items-center gap-2">
                      <span>Joined {date(item.joined_at)}</span>
                      <Show when={canRemove(item)}>
                        <Button
                          size="sm"
                          variant="ghost"
                          aria-label="Remove member"
                          class="text-destructive hover:text-destructive"
                          onClick={() => setRemoving(item)}
                        >
                          <Trash2 class="size-4" aria-hidden="true" />
                        </Button>
                      </Show>
                    </div>
                  </div>
                </Card>
              ),
            }
          : undefined
      }
      filterKey={roleFilter()}
      filterFields={[
        "actor_id",
        "role",
        (item) => nameOf(item) ?? "",
        (item) => handleOf(item) ?? "",
      ]}
      actions={
        props.data.length > 0 && (
          <Combobox
            aria-label="Filter by role"
            placeholder="All roles"
            class="w-36"
            options={roleFilterOptions}
            value={roleFilter()}
            onChange={(value) => setRoleFilter(value ?? "")}
          />
        )
      }
      sortFields={[
        {
          key: "actor_id",
          label: "Member",
          ascLabel: "A to Z",
          descLabel: "Z to A",
          comparator: (a, b) =>
            (nameOf(a) ?? a.actor_id).localeCompare(nameOf(b) ?? b.actor_id),
        },
        { key: "role", label: "Role" },
        {
          key: "joined_at",
          label: "Joined",
          ascLabel: "Oldest first",
          descLabel: "Newest first",
        },
      ]}
      columns={[
        {
          id: "member",
          header: "Member",
          cell: memberCell,
        },
        {
          id: "role",
          header: "Role",
          cell: roleCell,
        },
        {
          id: "joined",
          header: "Joined",
          class: "text-muted-foreground",
          cell: (item) => date(item.joined_at),
        },
        {
          id: "actions",
          header: "",
          class: "w-px whitespace-nowrap text-right",
          cell: (item) => (
            <Show when={canRemove(item)}>
              <Button
                size="sm"
                variant="ghost"
                aria-label="Remove member"
                class="text-destructive hover:text-destructive"
                onClick={() => setRemoving(item)}
              >
                <Trash2 class="size-4" aria-hidden="true" />
              </Button>
            </Show>
          ),
        },
      ]}
    />
    <Show keyed when={removing()}>
      {(member) => (
        <RemoveMemberDialog
          member={member}
          label={nameOf(member) ?? member.actor_id.slice(0, 8) + "…"}
          projectId={props.projectId}
          organizationId={props.organizationId}
          close={() => setRemoving(undefined)}
        />
      )}
    </Show>
    </>
  );
}
