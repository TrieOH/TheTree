import type { OrganizationMember } from "@trieoh/payssage-api/schemas";
import { InputLabel } from "@trieoh/ui-solid";
import { createSignal, Show, untrack } from "solid-js";
import Shield from "~icons/lucide/shield-check";
import UserMinus from "~icons/lucide/user-minus";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { act, ask, Problem } from "@/shared/lib/act";
import { useFindMember, useRemoveMember, useSetRole } from "../api";
import { findProblem, roles, type InvitationRole } from "../model/organization";
import { RoleField } from "./RoleField";
import { Effect } from "effect";

type MemberProps = {
  member: OrganizationMember;
  /** The e-mail, or a short ID when nobody looked for it yet. */
  name: string;
  close: () => void;
};

export function RoleDialog(props: MemberProps) {
  const member = untrack(() => props.member);
  const change = useSetRole(member.organization_id);
  const pending = () => change.result().isPending;
  const [role, setRole] = createSignal<InvitationRole>(
    member.role === "owner" ? "admin" : member.role,
  );
  const submit = () =>
    act(
      ask(
        () => change.mutateAsync({ id: member.member_id, role: role() }),
        "Não foi possível mudar. Tente de novo.",
        { "not-org-member": "Essa pessoa já saiu da equipe." },
      ),
      {
        done: `Agora é ${roles[role()].toLowerCase()}.`,
        after: props.close,
      },
    );
  return (
    <FormDialog
      title="Mudar permissão"
      description={props.name}
      icon={<Shield />}
      submitLabel="Salvar"
      pendingLabel="Salvando…"
      pending={pending()}
      disabled={role() === member.role}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <RoleField value={role()} disabled={pending()} onChange={setRole} />
    </FormDialog>
  );
}

/** The API removes by e-mail, and the list only has IDs, so both have to match. */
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
          hint="O Payssage só guarda o ID, então o e-mail confirma quem sai."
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
