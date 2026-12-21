import {
  removeOrganizationMember,
  removeProjectMember,
} from "@trieoh/identityx-api";
import type {
  OrganizationMember,
  ProjectMember,
} from "@trieoh/identityx-api/schemas";
import { Button, Dialog, InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal, createUniqueId } from "solid-js";
import { organizationKeys } from "@/features/organizations/api/query-keys";
import { projectKeys } from "@/features/projects/api/query-keys";
import { appQueryClient } from "@/shared/lib/query-client";
import { accessInput } from "./AccessFields";
import { actionError } from "./errors";

export type MemberItem = ProjectMember | OrganizationMember;

export function RemoveMemberDialog(props: {
  member: MemberItem;
  label: string;
  projectId?: string;
  organizationId?: string;
  close: () => void;
}) {
  const formId = createUniqueId();
  const [email, setEmail] = createSignal("");
  const [removing, setRemoving] = createSignal(false);
  const scope = () => (props.projectId ? "project" : "organization");

  async function confirm() {
    if (removing()) return;
    const targetEmail = email().trim();
    if (!targetEmail || !targetEmail.includes("@")) {
      toast.error("Enter the member's email address to confirm removal.");
      return;
    }
    setRemoving(true);
    const actorId = props.member.actor_id;
    try {
      const body = { actor_email: targetEmail };
      const { projectId, organizationId } = props;
      if (!projectId && !organizationId) throw new Error("Missing workspace.");
      const queryKey = projectId
        ? projectKeys.members(projectId)
        : organizationKeys.members(organizationId!);
      const memberEmail = props.member.email;
      if (
        memberEmail &&
        memberEmail.toLowerCase() !== targetEmail.toLowerCase()
      ) {
        toast.error("Enter the selected member’s email address.");
        return;
      }
      if (projectId) await removeProjectMember(projectId, body);
      else await removeOrganizationMember(organizationId!, body);
      await appQueryClient.cancelQueries({ queryKey, exact: true });
      if (memberEmail) {
        appQueryClient.setQueryData<MemberItem[]>(queryKey, (items) =>
          items?.filter((item) => item.actor_id !== actorId),
        );
      } else {
        await appQueryClient.invalidateQueries({ queryKey, exact: true });
      }
      toast.success(`Member removed from ${scope()}.`);
      props.close();
    } catch (err) {
      toast.error(
        actionError(err, "Could not remove this member. Please try again.", {
          404: "No member found with that email.",
          403: "You don’t have permission to remove members.",
        }),
      );
    } finally {
      setRemoving(false);
    }
  }

  return (
    <Dialog
      open
      role="alertdialog"
      class="font-body sm:max-w-105"
      title={`Remove ${props.label}?`}
      description={`Enter this member's email address to remove them from this ${scope()}.`}
      preventClose={removing()}
      onOpenChange={(open) => {
        if (!open && !removing()) props.close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={removing()} onClick={props.close}>
            Cancel
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="destructive"
            disabled={removing()}
          >
            {removing() ? "Removing…" : "Remove member"}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        novalidate
        class="text-sm"
        onSubmit={(event) => {
          event.preventDefault();
          void confirm();
        }}
      >
        <InputLabel
          {...accessInput}
          name="actor_email"
          type="email"
          label="Member email"
          placeholder="member@company.com"
          required
          value={email()}
          onInput={(event) => setEmail(event.currentTarget.value)}
        />
      </form>
    </Dialog>
  );
}
