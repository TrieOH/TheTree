import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import {
  addOrganizationMember,
  addOrganizationProjectMember,
  addProjectMember,
} from "@trieoh/identityx-api";
import type { OrganizationRole } from "@trieoh/identityx-api/schemas";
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
    | { projectId: string; organizationId?: string }
  ) & {
    close: () => void;
    added: () => void;
  },
) {
  const scope = () => (props.projectId ? "project" : "organization");
  const formId = createUniqueId();
  const [email, setEmail] = createSignal("");
  const [role, setRole] = createSignal<OrganizationRole>("member");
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
        actor_email: targetEmail,
        role: role(),
      };
      if (props.projectId !== undefined) {
        if (props.organizationId)
          await addOrganizationProjectMember(
            props.organizationId,
            props.projectId,
            body,
          );
        else await addProjectMember(props.projectId, body);
      } else await addOrganizationMember(props.organizationId, body);
      toast.success(`Member added to ${scope()}.`);
      props.added();
    } catch (err) {
      const status = httpStatus(err);
      const message =
        httpMessage(err) ??
        (status === 404
          ? "No account found with that email."
          : status === 409
            ? `This user is already a member of the ${scope()}.`
            : status === 403
              ? "You don’t have permission to add members."
              : "Could not add this member. Please try again.");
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
          Add member
        </span>
      }
      description={`Grant an existing IdentityX user access to this ${scope()}.`}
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
            {saving() ? "Adding…" : "Add member"}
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
          name="actor_email"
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
