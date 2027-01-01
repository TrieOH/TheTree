import type { OrganizationMember } from "@trieoh/payssage-api/schemas";
import { InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal, Show, untrack } from "solid-js";
import Shield from "~icons/lucide/shield-check";
import UserMinus from "~icons/lucide/user-minus";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { act, ask, Problem } from "@/shared/lib/act";
import { useFindMember, useRemoveMember, useRoleForm } from "../api";
import { findProblem, invitationRole, roles } from "../model/organization";
import { RoleField } from "./RoleField";
import { Effect } from "effect";

type MemberProps = {
  member: OrganizationMember;
  /** Or the e-mail, or a short ID when that is all there is. */
  name: string;
  close: () => void;
};

export function RoleDialog(props: MemberProps) {
  const member = untrack(() => props.member);
  const current = member.role === "owner" ? "admin" : member.role;
  const form = useRoleForm(member, current, (role) => {
    toast.success(`Agora é ${roles[role].toLowerCase()}.`);
    props.close();
  });
  const role = () => invitationRole(form.value("role"));
  return (
    <FormDialog
      title="Mudar permissão"
      description={props.name}
      icon={<Shield />}
      submitLabel="Salvar"
      pendingLabel="Salvando…"
      pending={form.saving()}
      error={form.failure()}
      disabled={!form.changed()}
      close={props.close}
      onSubmit={() => void form.submit()}
    >
      <RoleField
        value={role()}
        disabled={form.saving()}
        onChange={(next) => form.set("role", next)}
      />
    </FormDialog>
  );
}

/** The API removes by e-mail, which has to be the one of who was chosen. */
export function RemoveDialog(props: MemberProps & { email?: string }) {
  const { member, known } = untrack(() => ({
    member: props.member,
    known: props.email,
  }));
  const find = useFindMember(member.organization_id);
  const remove = useRemoveMember(member.organization_id);
  const pending = () => find.result().isPending || remove.result().isPending;
  const [email, setEmail] = createSignal(known ?? "");
  const [error, setError] = createSignal("");
  /** Says who has the e-mail, or why it isn't this person. */
  const check = (address: string) =>
    Effect.gen(function* () {
      const found = yield* ask(() => find.mutateAsync(address), findProblem);
      if (found.member_id !== member.member_id)
        yield* new Problem({
          text: "Esse e-mail é de outra pessoa da equipe.",
        });
    });
  async function submit() {
    const address = email().trim();
    setError("");
    await act(check(address), {
      onProblem: setError,
      after: () =>
        void act(
          ask(
            () => remove.mutateAsync(address),
            "Não foi possível remover. Tente de novo.",
          ),
          { done: "Pessoa removida da equipe.", after: props.close },
        ),
    });
  }
  return (
    <FormDialog
      danger
      title="Remover da equipe"
      description={props.name}
      icon={<UserMinus />}
      submitLabel="Remover"
      pendingLabel="Removendo…"
      pending={pending()}
      disabled={!email().trim()}
      close={props.close}
      onSubmit={(form) => {
        if (form.reportValidity()) void submit();
      }}
    >
      <p class="text-muted-foreground">
        A pessoa perde o acesso às carteiras na hora, e os convites que ela
        enviou são cancelados.
      </p>
      <Show when={!known}>
        <InputLabel
          {...accessInput}
          label="E-mail dessa pessoa"
          type="email"
          required
          autocomplete="off"
          value={email()}
          disabled={pending()}
          error={error() || undefined}
          hint="O e-mail não carregou. Digite para confirmar quem sai."
          onInput={(event) => {
            setEmail(event.currentTarget.value);
            setError("");
          }}
        />
      </Show>
      <Show when={known && error()}>
        <p
          role="alert"
          class="text-destructive dark:text-destructive-foreground"
        >
          {error()}
        </p>
      </Show>
    </FormDialog>
  );
}
