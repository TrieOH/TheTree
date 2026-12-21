import { assertDataResponse } from "@/shared/lib/api-response";
import { syncPendingInvitation } from "@/features/admin/api/invitations";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import {
  createOrganizationInvitation,
  createProjectInvitation,
} from "@trieoh/identityx-api";
import type { InvitationRole } from "@trieoh/identityx-api/schemas";
import { Button, Dialog, InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal, createUniqueId } from "solid-js";
import UserPlus from "~icons/lucide/user-plus";
import { actionError } from "@/features/admin/shell/errors";

const projectRoles = [
  { value: "member", label: "Member" },
  { value: "admin", label: "Admin" },
  { value: "owner", label: "Owner" },
];

const organizationRoles = [
  { value: "member", label: "Member — Access assigned projects" },
  { value: "admin", label: "Admin — Manage projects and members" },
  { value: "owner", label: "Owner — Full organization control" },
];

export function AddMemberDialog(
  props: (
    | {
        organizationId: string;
        projectId?: never;
      }
    | { projectId: string; organizationId?: never }
  ) & {
    close: () => void;
    added: () => void;
  },
) {
  const scope = () => (props.projectId ? "project" : "organization");
  const formId = createUniqueId();
  const [email, setEmail] = createSignal("");
  const [role, setRole] = createSignal<InvitationRole>("member");
  const [submitted, setSubmitted] = createSignal(false);
  const [saving, setSaving] = createSignal(false);

  const validEmail = () => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email().trim());
  const emailError = () =>
    submitted() && !validEmail() ? "Enter a valid email address." : undefined;

  async function submit() {
    if (saving()) return;
    setSubmitted(true);
    const targetEmail = email().trim();
    if (!validEmail()) return;

    setSaving(true);
    try {
      const body = {
        email: targetEmail,
        role: role(),
      };
      const result =
        props.projectId !== undefined
          ? await createProjectInvitation(props.projectId, body)
          : await createOrganizationInvitation(props.organizationId, body);
      assertDataResponse(result);
      await syncPendingInvitation(result.data);
      toast.success(`Invitation sent for ${scope()}.`);
      props.added();
    } catch (err) {
      toast.error(
        actionError(err, "Could not send invitation. Please try again.", {
          403: "You don’t have permission to invite members.",
          404: "Resource not found or you no longer have access.",
          409: "Already a member or invitation pending. Check the 50 pending invitation limit.",
        }),
      );
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog
      open
      class="font-body sm:max-w-115"
      title={
        <span class="flex items-center gap-3 font-heading text-xl tracking-tight">
          <span class="grid size-9 place-items-center rounded-lg border border-accent/20 bg-accent/10 text-accent">
            <UserPlus class="size-5" />
          </span>
          Invite by email
        </span>
      }
      description={`Invite someone to join this ${scope()}.`}
      preventClose={saving()}
      onOpenChange={(open) => {
        if (!open && !saving()) props.close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={saving()} onClick={props.close}>
            Cancel
          </Button>
          <Button type="submit" form={formId} disabled={saving()}>
            {saving() ? "Sending…" : "Invite by email"}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        novalidate
        class="space-y-4 text-sm"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <InputLabel
          {...accessInput}
          name="email"
          type="email"
          label="Email address"
          placeholder="member@company.com"
          required
          disabled={saving()}
          value={email()}
          error={emailError()}
          onInput={(e) => setEmail(e.currentTarget.value)}
        />
        <AccessSelect
          caption="Role"
          aria-label="Member role"
          placeholder="Select a role"
          options={props.projectId ? projectRoles : organizationRoles}
          value={role()}
          disabled={saving()}
          onChange={(value) => {
            if (value === "member" || value === "admin" || value === "owner")
              setRole(value);
          }}
        />
      </form>
    </Dialog>
  );
}
