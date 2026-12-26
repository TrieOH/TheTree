import { workspaceLink } from "@/shared/lib/workspace-search";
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
import { planTransfer, transferCandidates, transferDestinations } from "../model/transfer";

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
  const people = createMemo(() => transferCandidates(
    members().data ?? [],
    person(),
    lookup.query().data,
    auth.profile()?.id,
    props.project.owner_id,
  ));
  const transferOptions = createMemo(() =>
    transferDestinations(props.project.organization_id, orgs().data ?? []),
  );
  const plan = createMemo(() =>
    planTransfer(target(), transferOptions(), auth.profile()?.id, person()),
  );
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

  async function runTransfer() {
    const transfer = plan();
    if (!transfer || busy()) return;
    setBusy(true);
    try {
      const updated = await transferProjectOwnership(props.project, transfer.input);
      setConfirmTransfer(false);
      if (updated.pending_transfer) {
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
            disabled={!plan() || busy()}
            onClick={() => setConfirmTransfer(true)}
          >
            <ArrowRightLeft class="size-3.5" aria-hidden="true" />
            Transfer project
          </Button>
        </div>
      </div>
      <Show when={confirmTransfer() && plan()}>
        <Dialog
          open
          role="alertdialog"
          onOpenChange={(open) => {
            if (!open) setConfirmTransfer(false);
          }}
          title={`Transfer "${props.project.name}"?`}
          description={plan()?.description}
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
