import { invitationKeys } from "@/features/admin/api/query-keys";
import { appQueryClient } from "@/shared/lib/query-client";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import {
  createOrganizationInvitation,
  createProjectInvitation,
} from "@trieoh/identityx-api";
import type { InvitationRole } from "@trieoh/identityx-api/schemas";
import { Button, Dialog, InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal, createUniqueId } from "solid-js";
import UserPlus from "~icons/lucide/user-plus";
import { httpMessage, httpStatus } from "@/features/admin/shell/errors";

const roleOptions = [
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

  const emailError = () => {
    if (!submitted()) return undefined;
    const value = email().trim();
    if (!value || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value)) {
      return "Enter a valid email address.";
    }
    return undefined;
  };

  async function submit() {
    if (saving()) return;
    setSubmitted(true);
    const targetEmail = email().trim();
    if (!targetEmail || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(targetEmail)) return;

    setSaving(true);
    try {
      const body = {
        email: targetEmail,
        role: role(),
      };
      if (props.projectId !== undefined)
        await createProjectInvitation(props.projectId, body);
      else await createOrganizationInvitation(props.organizationId, body);
      toast.success(`Invitation sent for ${scope()}.`);
      void appQueryClient.invalidateQueries({ queryKey: invitationKeys.all });
      props.added();
    } catch (err) {
      const status = httpStatus(err);
      const message =
        httpMessage(err) ??
        (status === 404
          ? "Resource not found or you no longer have access."
          : status === 409
            ? `Already a member or invitation pending. Check the 50 pending invitation limit.`
            : status === 404 ? "Not found, or you no longer have access." : status === 403 ? "You don’t have permission to invite members."
              : "Could not send invitation. Please try again.");
      toast.error(message);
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
          options={
            props.projectId
              ? [
                  { value: "member", label: "Member" },
                  { value: "admin", label: "Admin" },
                  { value: "owner", label: "Owner" },
                ]
              : roleOptions
          }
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
