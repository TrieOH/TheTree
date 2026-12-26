import { workspaceLink } from "@/shared/lib/workspace-search";
import { Match } from "effect";
import { useNavigate } from "@tanstack/solid-router";
import type { Project } from "@trieoh/identityx-api/schemas";
import { createMemo, createSignal, Show } from "solid-js";
import { httpMessage } from "@/features/admin/shell/errors";
import { useQuery } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button, Dialog, toast } from "@trieoh/ui-solid";
import ArrowRightLeft from "~icons/lucide/arrow-right-left";
import Clock from "~icons/lucide/clock";
import { formatTimestamp } from "@/features/domains/model";
import { AccessSelect } from "@/features/admin/shell/AccessFields";
import { organizationsQueryOptions } from "@/features/organizations/api";
import {
  PersonSelect,
  type Person,
} from "@/features/profiles/ui/PersonSelect";
import {
  projectMembersQueryOptions,
  projectTransferQueryOptions,
} from "../api";
import {
  cancelPendingProjectTransfer,
  transferProjectOwnership,
} from "../api/mutations";
import { useAccountLookup } from "../api/people";
import { shortId } from "../model/actor";

export function TransferProject(props: { project: Project }) {
  const { auth } = useAuth();
  const navigate = useNavigate();
  const [busy, setBusy] = createSignal(false);
  const [target, setTarget] = createSignal("");
  const [person, setPerson] = createSignal<Person>();
  const [confirmTransfer, setConfirmTransfer] = createSignal(false);
  const orgs = useQuery(() => organizationsQueryOptions());
  const members = useQuery(() => ({
    ...projectMembersQueryOptions(props.project.id),
    enabled: target() === "other",
  }));
  const lookup = useAccountLookup();
  /** Members first, then whoever was found by handle or ID. */
  const people = createMemo((): Person[] => {
    const found = new Map<string, Person>();
    for (const member of members().data ?? [])
      found.set(member.actor_id, {
        id: member.actor_id,
        name: member.handle || member.email || shortId(member.actor_id),
        email: member.email,
      });
    for (const extra of [person(), lookup.query().data])
      if (extra && !found.has(extra.id)) found.set(extra.id, extra);
    // Moving it to yourself has its own option above.
    found.delete(auth.profile()?.id ?? "");
    found.delete(props.project.owner_id ?? "");
    return [...found.values()];
  });
  const pendingTransfer = useQuery(() =>
    projectTransferQueryOptions(props.project.id),
  );

  async function handleCancelTransfer() {
    if (busy()) return;
    setBusy(true);
    try {
      await cancelPendingProjectTransfer(props.project.id);
      toast.success("Pending transfer cancelled.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Could not cancel transfer.");
    } finally {
      setBusy(false);
    }
  }
  const transferOptions = () => [
    ...(props.project.organization_id
      ? [{ value: "personal", label: "My personal account" }]
      : []),
    { value: "other", label: "Another personal account" },
    ...(orgs()
      .data?.filter(
        (org) =>
          org.role !== "member" && org.id !== props.project.organization_id,
      )
      .map((org) => ({
        value: org.id,
        label: `${org.name} (@${org.slug})`,
      })) ?? []),
  ];
  const transferDescription = () => {
    const destination = target();
    const newOwner = person()?.name ?? "another account";
    const organization = orgs().data?.find((org) => org.id === destination);
    return Match.value(destination).pipe(
      Match.when("personal", () =>
        "Transfer this project to your personal account? You will own it directly. Organization membership will no longer grant access.",
      ),
      Match.when("other", () =>
        `Transfer this project to ${newOwner}? Once the transfer is complete, you will no longer be a project member and will lose access.`,
      ),
      Match.orElse(() => {
        return `Transfer this project to ${organization?.name ?? "that organization"}? Once the transfer is complete, your access will depend on your role in that organization.`;
      }),
    );
  };

  async function runTransfer() {
    const destination = target();
    if (!destination || busy()) return;
    setBusy(true);
    try {
      const actorId =
        destination === "other" ? person()?.id : auth.profile()?.id;
      const personal = destination === "personal" || destination === "other";
      const input = personal
        ? { target_actor_id: actorId }
        : { target_organization_id: destination };
      const updated = await transferProjectOwnership(props.project, input);
      setConfirmTransfer(false);
      if ("pending_transfer" in updated && updated.pending_transfer) {
        toast.success(
          "Transfer request sent. The new owner has 7 days to accept it.",
        );
        return;
      }
      toast.success("Project transferred.");
      const organizationID = updated.organization_id;
      await navigate({ ...workspaceLink(organizationID), replace: true });
    } catch (error) {
      toast.error(httpMessage(error) ?? "Could not transfer project.");
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <div class="overflow-hidden rounded-xl border border-border bg-card text-sm">
        <div class="border-b border-border px-4 py-3 sm:px-5">
          <h2 class="font-heading text-sm font-semibold tracking-tight">
            Transfer project
          </h2>
          <p class="mt-0.5 text-xs text-muted-foreground">
            Move this project to another organization or personal account.
          </p>
        </div>
        <div class="space-y-3.5 p-4 sm:p-5">
          <Show when={pendingTransfer().data}>
            {(transfer) => (
              <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-warning/40 bg-warning/10 px-3.5 py-3 text-xs">
                <div class="flex min-w-0 items-start gap-2.5">
                  <Clock
                    class="mt-0.5 size-4 shrink-0 text-warning"
                    aria-hidden="true"
                  />
                  <div class="space-y-0.5">
                    <p class="font-medium text-foreground">Transfer pending</p>
                    <p class="text-muted-foreground">
                      Waiting for the new owner to accept. Expires{" "}
                      {formatTimestamp(transfer().expires_at)}.
                    </p>
                  </div>
                </div>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={busy()}
                  onClick={() => void handleCancelTransfer()}
                >
                  Cancel transfer
                </Button>
              </div>
            )}
          </Show>
          <AccessSelect
            caption="Destination"
            aria-label="Transfer destination"
            searchable={false}
            value={target()}
            options={transferOptions()}
            onChange={setTarget}
          />
          <Show when={target() === "other"}>
            <PersonSelect
              caption="New owner"
              people={people()}
              value={person()?.id ?? ""}
              onChange={(id) =>
                setPerson(people().find((item) => item.id === id))
              }
              onSearch={lookup.search}
              loading={members().isPending || lookup.searching()}
              emptyMessage="Nobody found. Type the full @handle, or paste the account ID."
            />
          </Show>
        </div>
        <div class="flex items-center justify-end border-t border-border bg-background/30 px-4 py-3 sm:px-5">
          <Button
            type="button"
            variant="outline"
            disabled={
              !target() || (target() === "other" && !person()) || busy()
            }
            onClick={() => setConfirmTransfer(true)}
          >
            <ArrowRightLeft class="size-3.5" aria-hidden="true" />
            Transfer project
          </Button>
        </div>
      </div>
      <Show when={confirmTransfer()}>
        <Dialog
          open
          role="alertdialog"
          onOpenChange={(open) => {
            if (!open) setConfirmTransfer(false);
          }}
          title={`Transfer "${props.project.name}"?`}
          description={transferDescription()}
          footer={
            <>
              <Button
                type="button"
                variant="ghost"
                disabled={busy()}
                onClick={() => setConfirmTransfer(false)}
              >
                Cancel
              </Button>
              <Button
                type="button"
                variant="destructive"
                disabled={busy()}
                onClick={() => void runTransfer()}
              >
                {busy() ? "Transferring…" : "Transfer"}
              </Button>
            </>
          }
        >
          <p class="text-sm text-muted-foreground">
            Existing API keys, actors, and settings will move with the project.
          </p>
        </Dialog>
      </Show>
    </>
  );
}
