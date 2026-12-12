import { addOrganizationMember } from "@trieoh/identityx-api";
import type { OrganizationRole } from "@trieoh/identityx-api/schemas";
import {
  Button,
  Combobox,
  Dialog,
  FormError,
  Input,
  Label,
  toast,
} from "@trieoh/ui-solid";
import { createSignal, createUniqueId } from "solid-js";
import UserPlus from "~icons/lucide/user-plus";
import { httpStatus } from "@/features/admin/shell/errors";

const fieldClass =
  "h-10 rounded-md border-border bg-background px-3 text-sm shadow-none hover:bg-background hover:border-input focus-visible:border-accent focus-visible:ring-accent/20 focus-visible:ring-offset-0 aria-invalid:border-destructive";

const roleOptions = [
  { value: "member", label: "Member — Access assigned projects" },
  { value: "admin", label: "Admin — Manage projects and members" },
  { value: "owner", label: "Owner — Full organization control" },
];

export function AddMemberDialog(props: {
  organizationId: string;
  close: () => void;
  added: () => void;
}) {
  const formId = createUniqueId();
  const [email, setEmail] = createSignal("");
  const [role, setRole] = createSignal<OrganizationRole>("member");
  const [submitted, setSubmitted] = createSignal(false);
  const [saving, setSaving] = createSignal(false);
  const [error, setError] = createSignal("");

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
    setError("");
    const targetEmail = email().trim();
    if (!targetEmail || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(targetEmail)) return;

    setSaving(true);
    try {
      const result = await addOrganizationMember(props.organizationId, {
        actor_email: targetEmail,
        role: role(),
      });
      if (result.status !== 201) {
        throw result;
      }
      toast.success("Member added to organization.");
      props.added();
    } catch (err) {
      const status = httpStatus(err);
      setError(
        status === 404
          ? "No account found with that email."
          : status === 409
            ? "This user is already a member of the organization."
            : status === 403
              ? "You don’t have permission to add members."
              : "Could not add this member. Please try again.",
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
          Add member
        </span>
      }
      description="Grant an existing IdentityX user access to this organization."
      preventClose={saving()}
      closable={!saving()}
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
        <div class="grid gap-1.5">
          <Label for={formId + "-email"}>
            Email address <span aria-hidden="true" class="text-destructive">*</span>
          </Label>
          <Input
            id={formId + "-email"}
            class={fieldClass}
            name="actor_email"
            type="email"
            placeholder="member@company.com"
            required
            disabled={saving()}
            value={email()}
            aria-invalid={!!emailError()}
            aria-describedby={emailError() ? formId + "-error" : undefined}
            onInput={(e) => setEmail(e.currentTarget.value)}
          />
          <FormError id={formId + "-error"}>{emailError()}</FormError>
        </div>

        <div class="grid gap-1.5">
          <Label>Role</Label>
          <Combobox
            triggerClass={fieldClass}
            dropdownClass="z-100"
            aria-label="Member role"
            placeholder="Select a role"
            options={roleOptions}
            value={role()}
            disabled={saving()}
            onChange={(value) => {
              if (value === "member" || value === "admin" || value === "owner")
                setRole(value);
            }}
          />
        </div>

        <FormError>{error()}</FormError>
      </form>
    </Dialog>
  );
}
