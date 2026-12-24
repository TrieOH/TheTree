import { authField } from "./fieldStyle";
import { useAuthUI } from "./ui";
import { InputLabel, Button } from "@trieoh/ui-solid/auth";
import { createSignal } from "solid-js";
import { Eye, EyeOff } from "./Icons";

type InputType = NonNullable<Parameters<typeof InputLabel>[0]["type"]>;

export interface FormInputProps
  extends Pick<
    Parameters<typeof InputLabel>[0],
    "hint" | "required" | "minlength" | "maxlength"
  > {
  label: string;
  type?: string;
  value?: string;
  id?: string;
  name?: string;
  placeholder?: string;
  /** Validation message. A string is shown under the field; `true` only marks it invalid. */
  error?: string | boolean;
  autocomplete?: string;
  onInput?: (event: InputEvent & { currentTarget: HTMLInputElement }) => void;
  class?: string;
}

export function DefaultFormInput(props: FormInputProps) {
  const ui = useAuthUI();
  const [visible, setVisible] = createSignal(false);
  const password = () => props.type === "password";
  return (
    <InputLabel
      label={props.label}
      id={props.id}
      name={props.name}
      type={
        password() && visible() ? "text" : ((props.type ?? "text") as InputType)
      }
      endAdornment={
        password() && (
          <Button
            variant="ghost"
            size="icon"
            aria-label={visible() ? ui.text.hide : ui.text.show}
            class="text-muted-foreground"
            onClick={() => setVisible(!visible())}
          >
            {visible() ? <EyeOff size={17} /> : <Eye size={17} />}
          </Button>
        )
      }
      value={props.value ?? ""}
      placeholder={props.placeholder}
      autocomplete={props.autocomplete}
      hint={props.hint}
      required={props.required}
      minlength={props.minlength}
      maxlength={props.maxlength}
      error={
        typeof props.error === "string" && props.error ? props.error : undefined
      }
      aria-invalid={props.error === true ? true : undefined}
      onInput={props.onInput}
      class={props.class}
      variant="filled"
      shape={authField.shape}
      inputClass={authField.class}
    />
  );
}
