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
import { Avatar, Badge, Button, Dialog, toast } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import Mail from "~icons/lucide/mail";
import Send from "~icons/lucide/send";
import Trash2 from "~icons/lucide/trash-2";
import { invitationKeys } from "../api/query-keys";
import { httpMessage, httpStatus } from "./errors";

export function Invitations(props: {
  projectId?: string;
  organizationId?: string;
}) {
  const [busyId, setBusyId] = createSignal<string>();
  const [revoking, setRevoking] = createSignal<Invitation>();

  const query = useQuery(() => ({
    queryKey: invitationKeys.scope(props.organizationId, props.projectId),
    queryFn: async () => {
      const r = props.projectId
        ? await listProjectInvitations(props.projectId, { status: "pending" })
        : await listOrganizationInvitations(props.organizationId!, {
            status: "pending",
          });
      if (r.status !== 200) throw r;
      return r.data.items;
    },
  }));

  async function resend(id: string) {
    if (busyId()) return;
    setBusyId(id);
    try {
      if (props.projectId) await resendProjectInvitation(props.projectId, id);
      else await resendOrganizationInvitation(props.organizationId!, id);
      toast.success("Invitation resent.");
      await query().refetch();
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
      toast.success("Invitation revoked.");
      setRevoking(undefined);
      await query().refetch();
    } catch (e) {
      toast.error(httpMessage(e) ?? "Could not revoke invitation.");
    } finally {
      setBusyId(undefined);
    }
  }

  const count = () => query().data?.length ?? 0;

  return (
    <Show when={httpStatus(query().error) !== 403}>
      <section class="my-5 overflow-hidden rounded-xl border border-border bg-card text-sm">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-3 sm:px-5">
          <div class="flex items-center gap-2">
            <Mail class="size-4 text-muted-foreground" aria-hidden="true" />
            <h2 class="font-heading text-sm font-semibold tracking-tight">
              Pending invitations
            </h2>
            <Badge variant={count() >= 50 ? "warning" : "muted"}>
              {count()}/50
            </Badge>
          </div>
          <Show when={count() >= 50}>
            <span class="text-xs text-warning">
              Revoke an invitation before sending another.
            </span>
          </Show>
        </div>

        <Show when={query().isError}>
          <p role="alert" class="p-4 text-xs text-destructive sm:px-5">
            Could not load invitations.
          </p>
        </Show>

        <Show
          when={count() > 0}
          fallback={
            <Show when={!query().isPending && !query().isError}>
              <p class="px-4 py-5 text-xs text-muted-foreground sm:px-5">
                No pending invitations.
              </p>
            </Show>
          }
        >
          <div class="divide-y divide-border">
            <For each={query().data}>
              {(item) => (
                <div class="flex flex-col gap-3 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:px-5">
                  <div class="flex min-w-0 flex-1 items-center gap-3">
                    <Avatar
                      size="sm"
                      shape="pill"
                      name={item.email}
                      class="size-9 shrink-0 border-border bg-accent/10 text-accent"
                    />
                    <div class="min-w-0 flex-1">
                      <p class="truncate text-sm font-medium text-foreground">
                        {item.email}
                      </p>
                      <p class="mt-0.5 text-xs text-muted-foreground">
                        Expires{" "}
                        {new Date(item.expires_at).toLocaleDateString(
                          undefined,
                          { dateStyle: "medium" },
                        )}
                      </p>
                    </div>
                    <Badge
                      variant={item.role === "admin" ? "accent" : "muted"}
                      shape="soft"
                      class="shrink-0 capitalize sm:hidden"
                    >
                      {item.role}
                    </Badge>
                  </div>

                  <div class="flex items-center gap-2 sm:shrink-0">
                    <Badge
                      variant={item.role === "admin" ? "accent" : "muted"}
                      shape="soft"
                      class="mr-2 hidden capitalize sm:inline-flex"
                    >
                      {item.role}
                    </Badge>
                    <Button
                      size="sm"
                      variant="outline"
                      class="flex-1 sm:flex-none"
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
                      class="flex-1 text-destructive hover:text-destructive sm:flex-none sm:px-2.5"
                      disabled={Boolean(busyId())}
                      onClick={() => setRevoking(item)}
                    >
                      <Trash2 class="size-3.5" aria-hidden="true" />
                      <span class="sm:hidden">Revoke</span>
                    </Button>
                  </div>
                </div>
              )}
            </For>
          </div>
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
