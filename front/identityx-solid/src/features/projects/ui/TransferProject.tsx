import { workspaceLink } from "@/shared/lib/workspace-search";
import { Match } from "effect";
import { useNavigate } from "@tanstack/solid-router";
import type { Project } from "@trieoh/identityx-api/schemas";
import { createSignal, Show } from "solid-js";
import { httpMessage } from "@/features/admin/shell/errors";
import { useQuery } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button, Dialog, InputLabel, toast } from "@trieoh/ui-solid";
import ArrowRightLeft from "~icons/lucide/arrow-right-left";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { organizationsQueryOptions } from "@/features/organizations/api";
import { projectMembersQueryOptions } from "../api";
import { transferProjectOwnership } from "../api/mutations";
import { resolveTargetActor } from "../model/resolve-actor";

export function TransferProject(props: { project: Project }) {
  const { auth } = useAuth();
  const navigate = useNavigate();
  const [busy, setBusy] = createSignal(false);
  const [target, setTarget] = createSignal("");
  const [targetActor, setTargetActor] = createSignal("");
  const [confirmTransfer, setConfirmTransfer] = createSignal(false);
  const orgs = useQuery(() => organizationsQueryOptions());
  const members = useQuery(() => ({
    ...projectMembersQueryOptions(props.project.id),
    enabled: target() === "other",
  }));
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
  const destinationLabel = () => {
    const destination = target();
    const actor = targetActor().trim();
    const organization = orgs().data?.find((org) => org.id === destination);
    return Match.value(destination).pipe(
      Match.when("personal", () => "your personal account"),
      Match.when("other", () => actor || "another actor"),
      Match.orElse(() => organization?.name ?? "that organization"),
    );
  };

  async function runTransfer() {
    const destination = target();
    if (!destination || busy()) return;
    setBusy(true);
    try {
      const actorId =
        destination === "other"
          ? await resolveTargetActor(targetActor(), members().data)
          : auth.profile()?.id;
      const personal = destination === "personal" || destination === "other";
      if (personal && !actorId) {
        toast.error(
          "Could not find a user with that @handle, member email, or actor ID.",
        );
        return;
      }
      const input = personal
        ? { target_actor_id: actorId }
        : { target_organization_id: destination };
      const updated = await transferProjectOwnership(props.project, input);
      toast.success("Project transferred.");
      setConfirmTransfer(false);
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
          <AccessSelect
            caption="Destination"
            placeholder="Choose destination"
            aria-label="Transfer destination"
            searchable={false}
            value={target()}
            options={transferOptions()}
            onChange={setTarget}
          />
          <Show when={target() === "other"}>
            <InputLabel
              {...accessInput}
              name="actor"
              label="Target user (@handle, member email, or actor ID)"
              placeholder="@username or email@example.com"
              value={targetActor()}
              onInput={(e) => setTargetActor(e.currentTarget.value)}
              required
            />
          </Show>
        </div>
        <div class="flex items-center justify-end border-t border-border bg-background/30 px-4 py-3 sm:px-5">
          <Button
            type="button"
            variant="outline"
            disabled={!target() || busy()}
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
          description={`Transfer this project to ${destinationLabel()}? You may lose access depending on your role there.`}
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
