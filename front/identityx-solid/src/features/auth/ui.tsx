import {
  Button,
  Card,
  PageHeader,
  Callout,
  InputLabel,
  Separator,
  cn,
} from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import Eye from "~icons/lucide/eye";
import EyeOff from "~icons/lucide/eye-off";
import type { AuthUIComponents } from "@trieoh/identityx-sdk-ts-solid";
import { Logo } from "@/features/home/Brand";

type InputType = NonNullable<Parameters<typeof InputLabel>[0]["type"]>;

/**
 * Knobs for the auth look. Change them here, or replace a whole entry of
 * `authComponents` to take full control.
 */
const input = {
  variant: "outlined", // "outlined" | "underline" | "outlined-top" | "outlined-contained"
  shape: "soft", // see ui-solid `Shape`
  class: "min-h-10.5 bg-foreground/3 text-foreground",
} as const;

const buttonClass =
  "min-h-10.5 rounded-[7px] bg-accent font-[560] text-accent-foreground hover:bg-accent/90";

/** Plugs `@trieoh/ui-solid` into the SDK forms, so auth looks like the rest of the app. */
export const authComponents: AuthUIComponents = {
  Heading: (props) => (
    <PageHeader
      title={props.title}
      description={props.subtitle}
      class={cn(
        "text-center [&>div]:justify-center [&>p]:text-sm",
        props.compact ? "mb-4 [&_h1]:text-2xl" : "mb-6",
      )}
    />
  ),
  DataView: (props) => (
    <Card class="max-h-96 overflow-auto p-4 text-xs">
      <pre>{JSON.stringify(props.data, null, 2)}</pre>
    </Card>
  ),
  EmailSummary: (props) => (
    <Card class="flex items-center gap-2 px-3 py-1 text-sm">
      <span class="min-w-0 flex-1 truncate">{props.email}</span>
      <Button variant="link" size="sm" class="px-1" onClick={props.onEdit}>
        Alterar
      </Button>
    </Card>
  ),
  Input: (props) => {
    const [visible, setVisible] = createSignal(false);
    const password = () => props.type === "password";
    return (
      <InputLabel
        label={props.label}
        id={props.id}
        name={props.name}
        type={
          password() && visible()
            ? "text"
            : ((props.type ?? "text") as InputType)
        }
        endAdornment={
          password() && (
            <Button
              variant="ghost"
              size="icon"
              aria-label={visible() ? "Ocultar senha" : "Mostrar senha"}
              class="text-muted-foreground"
              onClick={() => setVisible(!visible())}
            >
              {visible() ? <EyeOff width={17} /> : <Eye width={17} />}
            </Button>
          )
        }
        value={props.value ?? ""}
        placeholder={props.placeholder}
        autocomplete={props.autocomplete}
        error={
          typeof props.error === "string" && props.error
            ? props.error
            : undefined
        }
        aria-invalid={props.error === true ? true : undefined}
        onInput={props.onInput}
        class={props.class}
        variant={input.variant}
        shape={input.shape}
        inputClass={input.class}
      />
    );
  },
  Button: (props) => (
    <Button
      type={props.type ?? "button"}
      disabled={props.disabled}
      onClick={props.onClick}
      size={props.size === "default" ? "md" : props.size}
      variant={props.variant === "secondary" ? "outline" : props.variant}
      class={cn(
        (!props.variant || props.variant === "default") && buttonClass,
        props.variant === "outline" &&
          "border-input bg-card text-foreground hover:bg-foreground/6",
        props.class,
      )}
    >
      {props.children}
    </Button>
  ),
  OAuthProviderButton: (props) => (
    <Button
      type="button"
      variant="outline"
      disabled={props.isLoading}
      onClick={props.onClick}
      class="min-h-10.5 w-full rounded-[7px] border-input bg-card text-foreground hover:bg-foreground/6"
    >
      <Logo name={props.provider === "github" ? "GitHub" : "Google"} />
      Continuar com {props.provider === "github" ? "GitHub" : "Google"}
    </Button>
  ),
  Divider: (props) => <Separator label={props.label} class="my-1" />,
  LinkButton: (props) => (
    <Button
      variant="link"
      size="sm"
      onClick={props.onClick}
      class={cn(
        "h-auto px-0 py-0 font-[560] text-accent",
        props.tone === "muted" && "text-muted-foreground hover:text-foreground",
        props.class,
      )}
    >
      {props.children}
    </Button>
  ),
  Notice: (props) => (
    <Callout
      tone={
        props.tone === "error"
          ? "destructive"
          : props.tone === "success"
            ? "success"
            : "info"
      }
      icon={null}
      class={props.class}
    >
      {props.children}
    </Callout>
  ),
};
