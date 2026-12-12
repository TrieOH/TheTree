import { messages, type AuthLocale } from "./messages";
export type { AuthLocale };
import {
  createComponent,
  createContext,
  useContext,
  type Component,
  type ParentProps,
} from "solid-js";
import type { ButtonProps } from "./DefaultButton";
import type { FormInputProps } from "./DefaultFormInput";
import type {
  DataViewProps,
  HeadingProps,
  EmailSummaryProps,
  DividerProps,
  LinkButtonProps,
  NoticeProps,
} from "./DefaultMisc";
import type { OAuthProviderButtonProps } from "./DefaultOAuthProviderButton";

/** Building blocks the Modern* forms render. Override any of them to match your design system. */
export interface AuthUIComponents {
  DataView: Component<DataViewProps>;
  Heading: Component<HeadingProps>;
  EmailSummary: Component<EmailSummaryProps>;
  Input: Component<FormInputProps>;
  Button: Component<ButtonProps>;
  OAuthProviderButton: Component<OAuthProviderButtonProps>;
  /** Line with a label, e.g. "ou", between providers and the form. */
  Divider: Component<DividerProps>;
  /** Text-style button: forgot password, switch view, back links. */
  LinkButton: Component<LinkButtonProps>;
  /** Inline message box: success, error or info. */
  Notice: Component<NoticeProps>;
}

export interface AuthUIValue {
  /** Tighter spacing and control heights, without the full-screen page chrome. */
  locale: AuthLocale;
  text: typeof messages.en;
  compact: boolean;
  components: Partial<AuthUIComponents>;
}

const AuthUIContext = createContext<AuthUIValue>({
  locale: "pt-BR",
  text: messages["pt-BR"],
  compact: false,
  components: {},
});

export interface AuthUIProviderProps extends ParentProps {
  locale?: AuthLocale;
  compact?: boolean;
  components?: Partial<AuthUIComponents>;
}

export function AuthUIProvider(props: AuthUIProviderProps) {
  const parent = useAuthUI();
  const components = { ...parent.components, ...props.components };
  const value: AuthUIValue = {
    get locale() {
      return props.locale ?? parent.locale;
    },
    get text() {
      return messages[this.locale];
    },
    get compact() {
      return props.compact ?? parent.compact;
    },
    get components() {
      return components;
    },
  };
  return createComponent(AuthUIContext, {
    value,
    get children() {
      return props.children;
    },
  });
}

export function useAuthUI(): AuthUIValue {
  return useContext(AuthUIContext);
}
