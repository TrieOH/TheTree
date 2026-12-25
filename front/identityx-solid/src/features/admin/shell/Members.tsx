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
import Calendar from "~icons/lucide/calendar-days";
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
import { SectionTabs } from "./SectionTabs";

type MemberItem = ProjectMember | OrganizationMember;

// With the invite card, a full three by three grid. Past that a table reads faster.
const MAX_CARDS = 8;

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
  const [confirming, setConfirming] = createSignal<{
    title: string;
    description: string;
    note: string;
    label: string;
    destructive?: boolean;
    run: () => void;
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
  async function mutate<T>(
    action: () => Promise<T>,
    redirect?: string,
    success?: (result: T) => string,
  ) {
    if (busy()) return;
    setBusy(true);
    try {
      const result = await action();
      if (redirect) {
        location.assign(redirect);
        return;
      }
      toast.success(success?.(result) ?? "Membership updated.");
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
  const labelOf = (item: MemberItem) => nameOf(item) ?? item.actor_id;

  const askRole = (item: MemberItem, role: "admin" | "member" | "owner") =>
    setConfirming({
      title: "Change member role?",
      description: `Change ${labelOf(item)} to ${role}?`,
      note: "Their permissions will update immediately.",
      label: "Change role",
      run: () => void mutate(() => changeMemberRole(props, item.actor_id, role)),
    });
  const askTransfer = (item: MemberItem, organizationId: string) =>
    setConfirming({
      title: "Transfer ownership?",
      description: `${labelOf(item)} will own this organization and its projects.`,
      note: "If it has projects, they may have to accept the project agreement first, within 7 days. You stay the owner until then.",
      label: "Transfer ownership",
      destructive: true,
      run: () =>
        void mutate(
          () => transferWorkspace(organizationId, item.actor_id),
          undefined,
          (organization) =>
            organization.pending_transfer
              ? `Waiting for ${labelOf(item)} to accept.`
              : "Ownership transferred.",
        ),
    });
  const askLeave = () =>
    setConfirming({
      title: props.projectId ? "Leave this project?" : "Leave this organization?",
      description: "You will lose access to it.",
      note: "To come back, someone who manages it has to invite you again.",
      label: "Leave",
      destructive: true,
      run: () => {
        const { projectId, organizationId } = props;
        void mutate<unknown>(
          () =>
            projectId
              ? leaveProject(projectId)
              : leaveOrganization(organizationId!),
          "/admin/projects",
        );
      },
    });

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
    const transferTo = () =>
      props.ownerId === currentActorId() && item.actor_id !== currentActorId()
        ? props.organizationId
        : undefined;
    const roleOptions = () => [
      { value: "member", label: "Member" },
      { value: "admin", label: "Admin" },
      ...(me()?.role === "owner" ? [{ value: "owner", label: "Owner" }] : []),
    ];

    return (
      <div class="flex flex-wrap items-center gap-1.5">
        <Show
          when={canEditRole() || transferTo()}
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
            width={176}
            ariaLabel={"Change role for " + (item.email ?? item.actor_id)}
            class="p-1 font-body text-xs"
            trigger={(trigger) => (
              <button
                {...trigger}
                type="button"
                disabled={busy()}
                class="inline-flex h-6.5 items-center gap-1.5 rounded-full pointer-coarse:h-9 border border-border bg-muted/70 px-2.5 text-xs font-medium capitalize text-foreground transition-colors hover:bg-muted disabled:opacity-50"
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
                <For each={canEditRole() ? roleOptions() : []}>
                  {(opt) => (
                    <button
                      type="button"
                      class="flex min-h-8 items-center justify-between rounded-md px-2.5 text-left capitalize hover:bg-muted pointer-coarse:min-h-11"
                      onClick={() => {
                        close();
                        if (
                          opt.value !== item.role &&
                          (opt.value === "admin" ||
                            opt.value === "member" ||
                            opt.value === "owner")
                        ) {
                          askRole(item, opt.value);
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
                <Show when={canEditRole() && transferTo()}>
                  <div class="my-0.5 h-px bg-border" />
                </Show>
                <Show when={transferTo()}>
                  {(organizationId) => (
                    <button
                      type="button"
                      class="flex min-h-8 items-center rounded-md px-2.5 text-left hover:bg-muted pointer-coarse:min-h-11"
                      onClick={() => {
                        const target = organizationId();
                        close();
                        askTransfer(item, target);
                      }}
                    >
                      Transfer ownership…
                    </button>
                  )}
                </Show>
              </div>
            )}
          </Popover>
        </Show>
        <Show when={isInherited(item)}>
          <Badge variant="secondary" shape="soft">
            Inherited
          </Badge>
        </Show>
      </div>
    );
  };

  const canInvite = () =>
    Boolean(props.onAdd) && (manager() || !props.data.length);
  // Counts everyone, so searching or filtering never swaps the layout.
  const showCards = () => props.data.length <= MAX_CARDS;
  const memberGrid = () => ({
    leading: canInvite()
      ? () => <NewEntryCard kind="member" onClick={invite} />
      : undefined,
    empty: (clearSearch: () => void) => {
      const clear = () => {
        clearSearch();
        setRoleFilter("");
      };
      return (
        <DirectoryEmptyState
          icon={<Users class="size-6 text-accent" />}
          title="No members yet"
          description={
            canInvite()
              ? "Invite someone to give them access."
              : "Nobody has access yet."
          }
          plural="members"
          actionLabel="Invite by email"
          create={canInvite() ? invite : undefined}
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
        <div class={directoryCardFooter + " flex-wrap py-1"}>
          {roleCell(item)}
          <div class="flex items-center gap-1">
            <span class="flex items-center gap-1.5">
              <Calendar class="size-3.5" aria-hidden="true" />
              <span>
                <span class="sr-only">Joined </span>
                {date(item.joined_at)}
              </span>
            </span>
            <Show when={canRemove(item)}>
              <Button
                size="sm"
                variant="ghost"
                aria-label="Remove member"
                class="-mr-2 px-2 text-destructive hover:text-destructive"
                onClick={() => setRemoving(item)}
              >
                <Trash2 class="size-4" aria-hidden="true" />
              </Button>
            </Show>
          </div>
        </div>
      </Card>
    ),
  });
  return (
    <>
      <Show when={manager()}>
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 class="font-heading text-xl font-semibold tracking-tight">
              Members
            </h1>
            <p class="mt-0.5 text-xs text-muted-foreground">
              Manage who has access and pending invitations.
            </p>
          </div>
          <SectionTabs
            ariaLabel="Members and invitations"
            value={tab()}
            onChange={setTab}
            items={[
              {
                id: "members",
                label: "Members",
                icon: Users,
                count: props.data.length,
              },
              { id: "invitations", label: "Invitations", icon: Mail },
            ]}
          />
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
          title="Members"
          hideHeading={props.hideHeading || manager()}
          tableClass="ix-compact-records ix-members"
          createAction={
            canInvite()
              ? { label: "Invite by email", onClick: invite }
              : undefined
          }
          data={filteredData()}
          grid={showCards() ? memberGrid() : undefined}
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
          class="mt-4"
          disabled={busy()}
          onClick={askLeave}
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
      <Show when={confirming()}>
        {(pending) => (
          <Dialog
            open
            role="alertdialog"
            onOpenChange={(open) => {
              if (!open) setConfirming(undefined);
            }}
            title={pending().title}
            description={pending().description}
            footer={
              <>
                <Button
                  type="button"
                  variant="ghost"
                  disabled={busy()}
                  onClick={() => setConfirming(undefined)}
                >
                  Cancel
                </Button>
                <Button
                  type="button"
                  variant={pending().destructive ? "destructive" : undefined}
                  disabled={busy()}
                  onClick={() => {
                    const { run } = pending();
                    setConfirming(undefined);
                    run();
                  }}
                >
                  {pending().label}
                </Button>
              </>
            }
          >
            <p class="text-sm text-muted-foreground">{pending().note}</p>
          </Dialog>
        )}
      </Show>
    </>
  );
}
