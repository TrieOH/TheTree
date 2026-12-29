import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import type { Organization } from "@trieoh/payssage-api/schemas";
import { InputLabel, toast } from "@trieoh/ui-solid";
import { untrack } from "solid-js";
import UserPlus from "~icons/lucide/user-plus";
import { filled } from "@/shared/lib/forms";
import { useInviteForm } from "../api";
import { invitationRole } from "../model/organization";
import { RoleField } from "./RoleField";

export function InviteDialog(props: { org: Organization; close: () => void }) {
  const form = useInviteForm(
    untrack(() => props.org.id),
    () => {
      toast.success("Convite enviado. O link vale por 7 dias.");
      props.close();
    },
  );
  const email = form.field("email");
  return (
    <FormDialog
      title="Convidar por e-mail"
      description={`Convite para participar de ${props.org.name}`}
      icon={<UserPlus />}
      submitLabel="Enviar convite"
      pendingLabel="Enviando…"
      pending={form.saving()}
      error={form.failure()}
      disabled={!filled(form.value("email"))}
      close={props.close}
      onSubmit={() => void form.submit()}
    >
      <InputLabel
        {...accessInput}
        label="E-mail do convidado"
        required
        type="email"
        placeholder="nome@exemplo.com"
        maxlength={254}
        disabled={form.saving()}
        {...email}
      />
      <RoleField
        value={invitationRole(form.value("role"))}
        disabled={form.saving()}
        onChange={(role) => form.set("role", role)}
      />
    </FormDialog>
  );
}
