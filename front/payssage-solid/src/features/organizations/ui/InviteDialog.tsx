import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import type { Organization } from "@trieoh/payssage-api/schemas";
import { InputLabel } from "@trieoh/ui-solid";
import { createSignal, untrack } from "solid-js";
import UserPlus from "~icons/lucide/user-plus";
import { act, ask } from "@/shared/lib/act";
import { useInvite } from "../api";
import type { InvitationRole } from "../model/organization";
import { RoleField } from "./RoleField";

const problems = {
  "invitation-pending": "Essa pessoa já tem um convite esperando resposta.",
  "too-many-invitations": "Já foram 20 convites hoje. Tente de novo amanhã.",
};

export function InviteDialog(props: { org: Organization; close: () => void }) {
  const invite = useInvite(untrack(() => props.org.id));
  const pending = () => invite.result().isPending;
  const [email, setEmail] = createSignal("");
  const [role, setRole] = createSignal<InvitationRole>("member");
  const submit = () =>
    act(
      ask(
        () => invite.mutateAsync({ email: email().trim(), role: role() }),
        "Não foi possível convidar. Confira o e-mail e tente de novo.",
        problems,
      ),
      {
        done: "Convite enviado. O link vale por 7 dias.",
        after: props.close,
      },
    );
  return (
    <FormDialog
      title="Convidar por e-mail"
      description={`Convite para participar de ${props.org.name}`}
      icon={<UserPlus />}
      submitLabel="Enviar convite"
      pendingLabel="Enviando…"
      pending={pending()}
      disabled={!email().trim()}
      close={props.close}
      onSubmit={(form) => {
        if (form.reportValidity()) void submit();
      }}
    >
      <InputLabel
        {...accessInput}
        label="E-mail do convidado"
        required
        type="email"
        name="email"
        placeholder="nome@exemplo.com"
        maxlength={254}
        disabled={pending()}
        value={email()}
        onInput={(event) => setEmail(event.currentTarget.value)}
      />
      <RoleField value={role()} disabled={pending()} onChange={setRole} />
    </FormDialog>
  );
}
