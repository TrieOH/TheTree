import {
  removeOrganizationMember,
  removeOrganizationProjectMember,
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
import { httpMessage, httpStatus } from "./errors";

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
      if (props.projectId) {
        if (props.organizationId) {
          await removeOrganizationProjectMember(
            props.organizationId,
            props.projectId,
            body,
          );
        } else {
          await removeProjectMember(props.projectId, body);
        }
        appQueryClient.setQueryData<ProjectMember[]>(
          projectKeys.members(props.projectId),
          (prev) => prev?.filter((item) => item.actor_id !== actorId) ?? [],
        );
      } else if (props.organizationId) {
        await removeOrganizationMember(props.organizationId, body);
        appQueryClient.setQueryData<OrganizationMember[]>(
          organizationKeys.members(props.organizationId),
          (prev) => prev?.filter((item) => item.actor_id !== actorId) ?? [],
        );
      }
      toast.success(`Member removed from ${scope()}.`);
      props.close();
    } catch (err) {
      const status = httpStatus(err);
      toast.error(
        httpMessage(err) ??
          (status === 404
            ? "No member found with that email."
            : status === 403
              ? "You don’t have permission to remove members."
              : "Could not remove this member. Please try again."),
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
