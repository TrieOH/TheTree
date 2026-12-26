import { changeMemberRole, transferWorkspace } from "../api/membership";
import { MemberIdentity } from "./MemberIdentity";
import { invitationKeys } from "../api/query-keys";
import { Invitations } from "./Invitations";
import { leaveOrganization, leaveProject } from "@trieoh/identityx-api";
import { appQueryClient } from "@/shared/lib/query-client";
import { httpMessage } from "./errors";
import type {
  OrganizationMember,
  ProjectMember,
} from "@trieoh/identityx-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import {
  Badge,
  Button,
  Card,
  Combobox,
  Dialog,
  Popover,
  toast,
} from "@trieoh/ui-solid";
import { createMemo, createSignal, For, Show } from "solid-js";
import ChevronDown from "~icons/lucide/chevron-down";
import Mail from "~icons/lucide/mail";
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
import { formatShortDate as date } from "@trieoh/shared-utils";
import { Records } from "./Records";

type MemberItem = ProjectMember | OrganizationMember;

const roleFilterOptions = [
  { value: "", label: "All roles" },
  { value: "owner", label: "Owner" },
  { value: "admin", label: "Admin" },
  { value: "member", label: "Member" },
];

const ROLE_VARIANTS = {
  owner: "accent",
  admin: "warning",
} as const;

function roleVariant(role: string) {
  const key = role.toLowerCase() as keyof typeof ROLE_VARIANTS;
  return ROLE_VARIANTS[key] ?? ("muted" as const);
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
  ownerId?: string;
  organizationId?: string;
  projectId?: string;
  data: MemberItem[];
  hideHeading?: boolean;
  onAdd?: () => void;
}) {
  const { auth } = useAuth();
  const [tab, setTab] = createSignal<"members" | "invitations">("members");
  const [roleFilter, setRoleFilter] = createSignal("");
  const [removing, setRemoving] = createSignal<MemberItem>();
  const [roleChange, setRoleChange] = createSignal<{
    member: MemberItem;
    role: "admin" | "member" | "owner";
  }>();
  const isInherited = (item: MemberItem) =>
    "inherited" in item && Boolean(item.inherited);
  const currentActorId = () => auth.profile()?.id;
  const me = createMemo(() =>
    props.data.find((member) => member.actor_id === currentActorId()),
  );
  const manager = () => me()?.role === "owner" || me()?.role === "admin";
  function invite() {
    const invitations = appQueryClient.getQueryData<unknown[]>(
      invitationKeys.scope(props.organizationId, props.projectId),
    );
    if (invitations && invitations.length >= 50) {
      toast.error("Revoke a pending invitation first. The limit is 50.");
      return;
    }
    props.onAdd?.();
  }
  const [busy, setBusy] = createSignal(false);
  async function mutate(action: () => Promise<unknown>, redirect?: string) {
    if (busy()) return;
    setBusy(true);
    try {
      await action();
      if (redirect) {
        location.assign(redirect);
        return;
      }
      toast.success("Membership updated.");
    } catch (e) {
      toast.error(httpMessage(e) ?? "Could not update membership.");
    } finally {
      setBusy(false);
    }
  }
  const canRemove = (item: MemberItem) =>
    manager() &&
    Boolean(props.projectId || props.organizationId) &&
    !isInherited(item) &&
    item.actor_id !== currentActorId() &&
    item.role.toLowerCase() !== "owner";

  const filteredData = createMemo(() => {
    const role = roleFilter();
    return role
      ? props.data.filter((item) => item.role.toLowerCase() === role)
      : props.data;
  });

  const nameOf = (item: MemberItem) =>
    (item.handle ? "@" + item.handle : undefined) || item.email || undefined;
  const handleOf = (item: MemberItem) => item.handle;

  const memberCell = (item: MemberItem) => (
    <MemberIdentity
      member={item}
      displayName={nameOf(item)}
      isMe={currentActorId() === item.actor_id}
    />
  );

  const roleCell = (item: MemberItem) => {
    const canEditRole = () =>
      Boolean(
        manager() &&
        item.actor_id !== currentActorId() &&
        !isInherited(item) &&
        props.ownerId !== item.actor_id &&
        (item.role !== "owner" || me()?.role === "owner"),
      );
    const roleOptions = () => [
      { value: "member", label: "Member" },
      { value: "admin", label: "Admin" },
      ...(me()?.role === "owner" ? [{ value: "owner", label: "Owner" }] : []),
    ];

    return (
      <div class="flex flex-wrap items-center gap-1.5">
        <Show
          when={canEditRole()}
          fallback={
            <Badge
              variant={roleVariant(item.role)}
              shape="soft"
              class="gap-1.5 capitalize"
            >
              <RoleIcon role={item.role} />
              {item.role}
            </Badge>
          }
        >
          <Popover
            align="end"
            width={148}
            ariaLabel={"Change role for " + (item.email ?? item.actor_id)}
            class="p-1 font-body text-xs"
            trigger={(trigger) => (
              <button
                {...trigger}
                type="button"
                disabled={busy()}
                class="inline-flex h-6.5 items-center gap-1.5 rounded-full border border-border bg-muted/70 px-2.5 text-xs font-medium capitalize text-foreground transition-colors hover:bg-muted disabled:opacity-50"
              >
                <RoleIcon role={item.role} />
                {item.role}
                <ChevronDown
                  class="size-3 text-muted-foreground"
                  aria-hidden="true"
                />
              </button>
            )}
          >
            {(close) => (
              <div class="flex flex-col gap-0.5">
                <For each={roleOptions()}>
                  {(opt) => (
                    <button
                      type="button"
                      class="flex items-center justify-between rounded-md px-2.5 py-1.5 text-left capitalize hover:bg-muted"
                      onClick={() => {
                        close();
                        if (
                          opt.value !== item.role &&
                          (opt.value === "admin" ||
                            opt.value === "member" ||
                            opt.value === "owner")
                        ) {
                          setRoleChange({ member: item, role: opt.value });
                        }
                      }}
                    >
                      <span>{opt.label}</span>
                      <Show when={opt.value === item.role}>
                        <span class="size-1.5 rounded-full bg-accent" />
                      </Show>
                    </button>
                  )}
                </For>
              </div>
            )}
          </Popover>
        </Show>
        <Show
          when={
            props.organizationId &&
            props.ownerId === currentActorId() &&
            item.actor_id !== currentActorId()
          }
        >
          <Button
            variant="ghost"
            size="sm"
            disabled={busy()}
            onClick={() => {
              const orgId = props.organizationId!;
              if (
                confirm(
                  "Transfer ownership of the organization and its projects to " +
                    (item.email ?? item.actor_id) +
                    "? You will no longer be a member of it.",
                )
              )
                void mutate(async () => {
                  const moved = await transferWorkspace(orgId, item.actor_id);
                  if (!moved.pending_transfer)
                    location.assign("/admin/projects");
                });
            }}
          >
            Transfer ownership
          </Button>
        </Show>
        <Show when={isInherited(item)}>
          <Badge variant="secondary" shape="soft">
            Inherited
          </Badge>
        </Show>
      </div>
    );
  };

  const showGrid = () => props.onAdd && props.organization && manager();
  const memberGrid = {
    leading: () => <NewEntryCard kind="member" onClick={invite} />,
    empty: (clearSearch: () => void) => {
      const clear = () => {
        clearSearch();
        setRoleFilter("");
      };
      return (
        <DirectoryEmptyState
          icon={<Users class="size-6 text-accent" />}
          title="No members yet"
          description="Invite someone to this organization."
          plural="members"
          actionLabel="Invite by email"
          create={invite}
          clearLabel={roleFilter() ? "Clear filters" : "Clear search"}
          clear={props.data.length ? clear : undefined}
        />
      );
    },
    card: (item: MemberItem) => (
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
  };
  return (
    <>
      <Show when={manager()}>
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 class="font-heading text-xl font-semibold tracking-tight">
              {props.organization ? "Organization members" : "Members"}
            </h1>
            <p class="mt-0.5 text-xs text-muted-foreground">
              Manage workspace members and pending invitations.
            </p>
          </div>
          <div class="grid w-full grid-cols-2 rounded-lg border border-border bg-card p-1 sm:inline-flex sm:w-auto">
            <button
              type="button"
              class={`inline-flex items-center justify-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors ${
                tab() === "members"
                  ? "bg-accent/15 text-foreground"
                  : "text-muted-foreground hover:text-foreground"
              }`}
              onClick={() => setTab("members")}
            >
              <Users
                class={`size-3.5 ${tab() === "members" ? "text-accent" : ""}`}
                aria-hidden="true"
              />
              Members
              <span class="rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">
                {props.data.length}
              </span>
            </button>
            <button
              type="button"
              class={`inline-flex items-center justify-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors ${
                tab() === "invitations"
                  ? "bg-accent/15 text-foreground"
                  : "text-muted-foreground hover:text-foreground"
              }`}
              onClick={() => setTab("invitations")}
            >
              <Mail
                class={`size-3.5 ${tab() === "invitations" ? "text-accent" : ""}`}
                aria-hidden="true"
              />
              Invitations
            </button>
          </div>
        </div>
      </Show>
      <Show
        when={!manager() || tab() === "members"}
        fallback={
          <Invitations
            projectId={props.projectId}
            organizationId={props.organizationId}
          />
        }
      >
        <Records<MemberItem>
          title={props.organization ? "Organization members" : "Members"}
          hideHeading={props.hideHeading || manager()}
          tableClass="ix-compact-records ix-members"
          createAction={
            !props.organization &&
            props.onAdd &&
            (manager() || !props.data.length)
              ? { label: "Invite by email", onClick: invite }
              : undefined
          }
          data={filteredData()}
          grid={showGrid() ? memberGrid : undefined}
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
                (nameOf(a) ?? a.actor_id).localeCompare(
                  nameOf(b) ?? b.actor_id,
                ),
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
      </Show>
      <Show
        when={me() && !isInherited(me()!) && props.ownerId !== currentActorId()}
      >
        <Button
          variant="outline"
          disabled={busy()}
          onClick={() => {
            const project = props.projectId;
            const org = props.organizationId!;
            if (confirm("Leave this workspace? You will lose member access."))
              void mutate(
                () =>
                  project ? leaveProject(project) : leaveOrganization(org),
                "/admin/projects",
              );
          }}
        >
          Leave {props.projectId ? "project" : "organization"}
        </Button>
      </Show>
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
      <Show when={roleChange()}>
        {(pending) => (
          <Dialog
            open
            role="alertdialog"
            onOpenChange={(open) => {
              if (!open) setRoleChange(undefined);
            }}
            title="Change member role?"
            description={`Change ${nameOf(pending().member) ?? pending().member.email ?? pending().member.actor_id} to ${pending().role}?`}
            footer={
              <>
                <Button
                  type="button"
                  variant="ghost"
                  disabled={busy()}
                  onClick={() => setRoleChange(undefined)}
                >
                  Cancel
                </Button>
                <Button
                  type="button"
                  disabled={busy()}
                  onClick={() => {
                    const { member, role } = pending();
                    setRoleChange(undefined);
                    void mutate(() =>
                      changeMemberRole(props, member.actor_id, role),
                    );
                  }}
                >
                  Confirm
                </Button>
              </>
            }
          >
            <p class="text-sm text-muted-foreground">
              Their permissions will update immediately.
            </p>
          </Dialog>
        )}
      </Show>
    </>
  );
}
