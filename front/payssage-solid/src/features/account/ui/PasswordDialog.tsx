import { Button, cn, InputLabel, type InputLabelProps } from "@trieoh/ui-solid";
import { createSignal, For } from "solid-js";
import Check from "~icons/lucide/check";
import Circle from "~icons/lucide/circle";
import Eye from "~icons/lucide/eye";
import EyeOff from "~icons/lucide/eye-off";
import Key from "~icons/lucide/key-round";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { problemId } from "@/shared/lib/api-response";
import { act, ask } from "@/shared/lib/act";
import { useChangePassword } from "../api/security";
import {
  canChangePassword,
  passwordRules,
  type PasswordForm,
} from "../model/security";

function PasswordField(props: Omit<InputLabelProps, "type" | "endAdornment">) {
  const [shown, setShown] = createSignal(false);
  return (
    <InputLabel
      {...accessInput}
      {...props}
      required
      type={shown() ? "text" : "password"}
      endAdornment={
        <Button
          size="icon"
          variant="ghost"
          class="text-muted-foreground"
          disabled={props.disabled}
          aria-label={shown() ? "Ocultar senha" : "Mostrar senha"}
          onClick={() => setShown((value) => !value)}
        >
          {shown() ? <EyeOff class="size-4" /> : <Eye class="size-4" />}
        </Button>
      }
    />
  );
}

/** Each rule is checked while the person types, so none is a surprise. */
const Rules = (props: { text: string }) => (
  <ul
    aria-label="A nova senha precisa de"
    class="grid grid-cols-2 gap-x-3 gap-y-1.5 px-0.5 text-xs"
  >
    <For each={passwordRules}>
      {(rule) => {
        const met = () => rule.met(props.text);
        return (
          <li
            class={cn(
              "flex items-center gap-1.5 transition-colors",
              met() ? "text-foreground" : "text-muted-foreground",
            )}
          >
            {met() ? (
              <Check class="size-3.5 text-success" aria-hidden="true" />
            ) : (
              <Circle class="size-3.5 opacity-50" aria-hidden="true" />
            )}
            {rule.label}
            <span class="sr-only">{met() ? ", pronto" : ", falta"}</span>
          </li>
        );
      }}
    </For>
  </ul>
);

export function PasswordDialog(props: { close: () => void }) {
  const change = useChangePassword();
  const pending = () => change.result().isPending;
  const [form, setForm] = createSignal<PasswordForm>({
    current: "",
    next: "",
    again: "",
  });
  const [error, setError] = createSignal<{ field: string; text: string }>();
  const edit =
    (key: keyof PasswordForm) =>
    (event: { currentTarget: HTMLInputElement }) => {
      const { value } = event.currentTarget;
      setForm((old) => ({ ...old, [key]: value }));
      setError(undefined);
    };
  const errorOf = (field: keyof PasswordForm) =>
    error()?.field === field ? error()?.text : undefined;
  /** Only once it can't become the same by typing more. */
  const differs = () => !form().next.startsWith(form().again);
  async function submit() {
    const { current, next } = form();
    if (!canChangePassword(form())) return;
    await act(
      ask(
        () => change.mutateAsync({ current, next }),
        "Não foi possível alterar a senha. Tente de novo.",
        { "invalid-current-password": "A senha atual não confere." },
      ),
      {
        onProblem: (text, cause) =>
          setError({
            field:
              problemId(cause) === "invalid-current-password"
                ? "current"
                : "next",
            text,
          }),
      },
    );
  }
  return (
    <FormDialog
      title="Alterar senha"
      description="Depois, você entra de novo em todos os aparelhos."
      icon={<Key />}
      submitLabel="Alterar senha"
      pendingLabel="Alterando…"
      pending={pending()}
      disabled={!canChangePassword(form())}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <PasswordField
        label="Senha atual"
        autocomplete="current-password"
        value={form().current}
        disabled={pending()}
        error={errorOf("current")}
        onInput={edit("current")}
      />
      <div class="grid gap-2.5 border-t border-border pt-4">
        <PasswordField
          label="Nova senha"
          autocomplete="new-password"
          maxlength={72}
          value={form().next}
          disabled={pending()}
          error={errorOf("next")}
          onInput={edit("next")}
        />
        <Rules text={form().next} />
      </div>
      <PasswordField
        label="Repita a nova senha"
        autocomplete="new-password"
        maxlength={72}
        value={form().again}
        disabled={pending()}
        error={differs() ? "As senhas não são iguais." : undefined}
        onInput={edit("again")}
      />
    </FormDialog>
  );
}
