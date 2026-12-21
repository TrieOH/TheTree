import { assertDataResponse } from "@/shared/lib/api-response";
import { syncPendingInvitation } from "../api/invitations";
import { useQuery } from "@trieoh/front-core-solid";
import {
  listOrganizationInvitations,
  listProjectInvitations,
  resendOrganizationInvitation,
  resendProjectInvitation,
  revokeOrganizationInvitation,
  revokeProjectInvitation,
} from "@trieoh/identityx-api";
import type { Invitation } from "@trieoh/identityx-api/schemas";
import {
  Avatar,
  Badge,
  Button,
  Combobox,
  Dialog,
  PaginatedContainer,
  toast,
} from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import Clock from "~icons/lucide/clock";
import Mail from "~icons/lucide/mail";
import RefreshCw from "~icons/lucide/refresh-cw";
import Send from "~icons/lucide/send";
import Trash2 from "~icons/lucide/trash-2";
import { appQueryClient } from "@/shared/lib/query-client";
import { invitationKeys } from "../api/query-keys";
import { httpMessage, httpStatus } from "./errors";

const MAX_PENDING_INVITATIONS = 50;

const roleFilterOptions = [
  { value: "", label: "All roles" },
  { value: "owner", label: "Owner" },
  { value: "admin", label: "Admin" },
  { value: "member", label: "Member" },
];

export function Invitations(props: {
  projectId?: string;
  organizationId?: string;
}) {
  const [busyId, setBusyId] = createSignal<string>();
  const [revoking, setRevoking] = createSignal<Invitation>();
  const [search, setSearch] = createSignal("");
  const [roleFilter, setRoleFilter] = createSignal("");

  const queryKey = () =>
    invitationKeys.scope(props.organizationId, props.projectId);

  const query = useQuery(() => ({
    queryKey: queryKey(),
    queryFn: async () => {
      const r = props.projectId
        ? await listProjectInvitations(props.projectId, { status: "pending" })
        : await listOrganizationInvitations(props.organizationId!, {
            status: "pending",
          });
      assertDataResponse(r);
      return r.data.items;
    },
  }));

  async function resend(id: string) {
    if (busyId()) return;
    setBusyId(id);
    try {
      const result = props.projectId
        ? await resendProjectInvitation(props.projectId, id)
        : await resendOrganizationInvitation(props.organizationId!, id);
      assertDataResponse(result);
      await syncPendingInvitation(result.data);
      toast.success("Invitation resent.");
    } catch (e) {
      toast.error(httpMessage(e) ?? "Could not resend invitation.");
    } finally {
      setBusyId(undefined);
    }
  }

  async function confirmRevoke() {
    const target = revoking();
    if (!target || busyId()) return;
    setBusyId(target.id);
    try {
      if (props.projectId) {
        await revokeProjectInvitation(props.projectId, target.id);
      } else {
        await revokeOrganizationInvitation(props.organizationId!, target.id);
      }
      appQueryClient.setQueryData<Invitation[]>(queryKey(), (prev) =>
        prev?.filter((item) => item.id !== target.id),
      );
      toast.success("Invitation revoked.");
      setRevoking(undefined);
    } catch (e) {
      toast.error(httpMessage(e) ?? "Could not revoke invitation.");
    } finally {
      setBusyId(undefined);
    }
  }

  const items = () => query().data ?? [];
  const filteredItems = () => {
    const role = roleFilter();
    return role
      ? items().filter((item) => item.role.toLowerCase() === role)
      : items();
  };
  const atLimit = () => items().length >= MAX_PENDING_INVITATIONS;
  const hasFilters = () => Boolean(search().trim() || roleFilter());

  return (
    <Show when={httpStatus(query().error) !== 403}>
      <section class="space-y-4">
        <Show when={atLimit()}>
          <div class="rounded-xl border border-warning/40 bg-warning/10 px-4 py-3 text-xs text-warning">
            Limit of {MAX_PENDING_INVITATIONS} pending invitations reached.
            Revoke an invitation before sending another.
          </div>
        </Show>

        <Show
          when={!query().isError}
          fallback={
            <div
              role="alert"
              class="flex flex-col items-center justify-center gap-3 rounded-xl border border-border bg-card px-6 py-10 text-center"
            >
              <p class="text-sm text-destructive">
                Could not load invitations.
              </p>
              <Button
                size="sm"
                variant="outline"
                onClick={() => void query().refetch()}
              >
                <RefreshCw class="size-3.5" aria-hidden="true" />
                Try again
              </Button>
            </div>
          }
        >
          <PaginatedContainer<Invitation>
            items={filteredItems()}
            filterValue={search()}
            filterDebounceMs={0}
            onFilterChange={items().length > 0 ? setSearch : undefined}
            filterPlaceholder="Search pending invitations"
            filterFields={["email", "role"]}
            pageResetKey={roleFilter()}
            headerActions={
              <Show when={items().length > 0}>
                <Combobox
                  aria-label="Filter invitations by role"
                  placeholder="All roles"
                  value={roleFilter()}
                  onChange={setRoleFilter}
                  options={roleFilterOptions}
                  class="w-34"
                />
              </Show>
            }
            sortFields={
              items().length > 0
                ? [
                    { key: "expires_at", label: "Expires" },
                    { key: "email", label: "Email" },
                  ]
                : undefined
            }
            locale="en"
            layout="grid"
            minItemWidth="16.5rem"
            gap="3"
            maxRows={(columns) => (columns === 1 ? 6 : 3)}
            itemLabel="pending invitations"
            renderItems={(rows) => (
              <For keyed each={rows}>
                {(item) => (
                  <div class="flex flex-col justify-between gap-2.5 rounded-xl border border-border bg-card p-3 transition-colors hover:border-border/80 hover:bg-foreground/2">
                    <div class="flex min-w-0 items-center gap-2.5">
                      <Avatar
                        size="sm"
                        shape="pill"
                        name={item.email}
                        class="size-8 shrink-0 border-border bg-accent/10 text-accent"
                      />
                      <div class="min-w-0 flex-1">
                        <p
                          class="truncate text-sm font-medium text-foreground"
                          title={item.email}
                        >
                          {item.email}
                        </p>
                        <p class="mt-0.5 flex items-center gap-1 text-[11px] text-muted-foreground">
                          <Clock class="size-3 shrink-0" aria-hidden="true" />
                          Expires{" "}
                          {new Date(item.expires_at).toLocaleDateString(
                            "en-US",
                            {
                              month: "short",
                              day: "numeric",
                              year: "numeric",
                            },
                          )}
                        </p>
                      </div>
                    </div>

                    <div class="flex items-center justify-between gap-2 border-t border-border/70 pt-2.5">
                      <Badge
                        variant={item.role === "admin" ? "accent" : "muted"}
                        shape="soft"
                        class="capitalize"
                      >
                        {item.role}
                      </Badge>
                      <div class="flex items-center gap-1">
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={Boolean(busyId())}
                          onClick={() => void resend(item.id)}
                        >
                          <Send class="size-3.5" aria-hidden="true" />
                          Resend
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          aria-label={`Revoke invitation for ${item.email}`}
                          class="px-2 text-destructive hover:text-destructive"
                          disabled={Boolean(busyId())}
                          onClick={() => setRevoking(item)}
                        >
                          <Trash2 class="size-3.5" aria-hidden="true" />
                        </Button>
                      </div>
                    </div>
                  </div>
                )}
              </For>
            )}
            emptyState={
              <Show when={!query().isPending}>
                <div class="flex flex-col items-center justify-center rounded-xl border border-border bg-card px-6 py-12 text-center">
                  <div class="mb-3 flex size-11 items-center justify-center rounded-full border border-border bg-muted/50 text-muted-foreground">
                    <Mail class="size-5" aria-hidden="true" />
                  </div>
                  <p class="font-heading text-sm font-semibold text-foreground">
                    {hasFilters()
                      ? "No matching invitations"
                      : "No pending invitations"}
                  </p>
                  <p class="mt-1 max-w-sm text-xs text-muted-foreground">
                    {hasFilters()
                      ? "Try a different email or clear the active filters."
                      : "Invitations sent by email will appear here until they are accepted, expire, or get revoked."}
                  </p>
                  <Show when={hasFilters()}>
                    <Button
                      size="sm"
                      variant="outline"
                      class="mt-4"
                      onClick={() => {
                        setSearch("");
                        setRoleFilter("");
                      }}
                    >
                      Clear filters
                    </Button>
                  </Show>
                </div>
              </Show>
            }
          />
        </Show>
      </section>

      <Show when={revoking()}>
        {(item) => (
          <Dialog
            open
            role="alertdialog"
            onOpenChange={(open) => {
              if (!open) setRevoking(undefined);
            }}
            title="Revoke invitation?"
            description={`Revoke the pending invitation sent to ${item().email}? They will no longer be able to accept it.`}
            footer={
              <>
                <Button
                  type="button"
                  variant="ghost"
                  disabled={Boolean(busyId())}
                  onClick={() => setRevoking(undefined)}
                >
                  Cancel
                </Button>
                <Button
                  type="button"
                  variant="destructive"
                  disabled={Boolean(busyId())}
                  onClick={() => void confirmRevoke()}
                >
                  {busyId() ? "Revoking…" : "Revoke"}
                </Button>
              </>
            }
          >
            <p class="text-sm text-muted-foreground">
              You can send a new invitation at any time.
            </p>
          </Dialog>
        )}
      </Show>
    </Show>
  );
}
