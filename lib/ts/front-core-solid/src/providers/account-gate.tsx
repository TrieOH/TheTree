import {
  AuthLayout,
  AuthUIProvider,
  Heading,
  ModernSetPassword,
  useAuth,
  useAuthUI,
} from "@trieoh/identityx-sdk-ts-solid";
import { Toaster, toast } from "@trieoh/ui-solid";
import {
  createSignal,
  Show,
  onCleanup,
  type Component,
  type ParentProps,
} from "solid-js";

type PasswordPageProps = ParentProps<{ title: string; description: string }>;

const DefaultPasswordPage: Component<PasswordPageProps> = (props) => (
  <AuthLayout>
    <div class="z-10 flex w-full max-w-md flex-col">
      <Heading
        compact={false}
        title={props.title}
        subtitle={props.description}
      />
      {props.children}
    </div>
  </AuthLayout>
);

/**
 * Blocks the app behind the SDK's set-password screen while the signed-in
 * account has no password (e.g. it was created through social login).
 */
export interface AccountGateProps {
  locale: "pt" | "en";
  /** Wraps the set-password form. Defaults to the SDK's auth layout. */
  passwordPage?: Component<PasswordPageProps>;
  /** The password was saved and the app is unblocked. Optional, e.g. for a toast. */
  onPasswordSet?: () => void;
  /** The user chose to sign out. Defaults to going to `/auth`. */
  onSignOut?: () => void;
  /** Saving the password failed. Defaults to an error toast. */
  onFailed?: (message: string, trace?: string[]) => void;
}

export function AccountGate(props: ParentProps<AccountGateProps>) {
  const { auth, isAuthenticated } = useAuth();
  const [required, setRequired] = createSignal(false);
  // The server accepted the password. The profile is not always reactive
  // (the default SDK reads it from the tokens), so this releases the gate
  // without waiting for it, and without reloading the page.
  const [passwordSet, setPasswordSet] = createSignal(false);
  const requirePassword = () => {
    setPasswordSet(false);
    setRequired(true);
  };
  window.addEventListener("identityx:password-required", requirePassword);
  onCleanup(() =>
    window.removeEventListener("identityx:password-required", requirePassword),
  );
  const PasswordPage = props.passwordPage ?? DefaultPasswordPage;
  const locale = () => (props.locale === "pt" ? "pt-BR" : "en");
  return (
    <Show
      when={
        passwordSet() ||
        (!required() &&
          !(isAuthenticated() && auth.profile()?.has_password === false))
      }
      fallback={
        <AuthUIProvider locale={locale()}>
          <PasswordPageContent
            page={PasswordPage}
            onPasswordSet={() => {
              setPasswordSet(true);
              setRequired(false);
              props.onPasswordSet?.();
            }}
            onSignOut={props.onSignOut}
            onFailed={props.onFailed}
          />
          {/* The router (and its toaster) is not mounted while the gate blocks. */}
          <Toaster />
        </AuthUIProvider>
      }
    >
      {props.children}
    </Show>
  );
}

function PasswordPageContent(
  props: { page: Component<PasswordPageProps> } & Pick<
    AccountGateProps,
    "onPasswordSet" | "onSignOut" | "onFailed"
  >,
) {
  const ui = useAuthUI();
  const Page = props.page;
  return (
    <Page
      title={ui.text.setPasswordTitle}
      description={ui.text.setPasswordDescription}
    >
      <ModernSetPassword
        onSuccess={() => props.onPasswordSet?.()}
        onSignOut={() =>
          (props.onSignOut ?? (() => window.location.replace("/auth")))()
        }
        onFailed={(message, trace) =>
          (props.onFailed ?? ((m) => void toast.error(m)))(message, trace)
        }
      />
    </Page>
  );
}
