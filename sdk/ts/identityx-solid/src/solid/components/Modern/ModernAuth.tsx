import { createSignal, untrack, type ParentProps } from "solid-js";
import type { JSX } from "@solidjs/web";
import { Button } from "./Shared/Button";
import { Key, Loader2 } from "./Shared/Icons";
import { AuthLayout, type AuthLayoutProps } from "./Shared/AuthLayout";
import { Heading, LinkButton } from "./Shared/Misc";
import { AnimatedHeight, ViewTransition } from "./Shared/motion";
import {
  AuthUIProvider,
  useAuthUI,
  type AuthUIComponents,
  type AuthLocale,
} from "./Shared/ui";
import { ModernSignIn } from "./ModernSignIn";
import { ModernSignUp, type SignUpLegalDocument } from "./ModernSignUp";
import { ModernForgotPassword } from "./ModernForgotPassword";

export type AuthView = "signin" | "signup" | "forgot-password";

export type AuthPreviewAction = AuthView | "google" | "github";

export interface ModernAuthProps {
  /** Local demo mode. Skip provider discovery and all submissions. Receives only the action name. */
  preview?: (action: AuthPreviewAction) => void;
  /** Set to div when embedded in a page that already owns the main landmark. */
  as?: AuthLayoutProps["as"];
  initialView?: AuthView;
  locale?: AuthLocale;
  /** Customize the title, subtitle and navigation copy for each view. */
  labels?: Partial<Record<AuthView, Partial<AuthViewLabels>>>;
  onLoginSuccess?: () => Promise<void>;
  onSignUpSuccess?: (message?: string) => Promise<void>;
  onFailed?: (message: string, trace?: string[]) => Promise<void>;
  providers?: ("google" | "github")[];
  /** Documents the person has to accept to sign up. */
  legalDocuments?: SignUpLegalDocument[];
  legalDocumentsState?: "loading" | "error" | "ready";
  /** The API refused the versions sent. Load `legalDocuments` again. */
  onLegalDocumentsChanged?: () => Promise<void> | void;
  backLink?: ParentProps["children"];
  /** `page` pins the back link to the page corner; `form` puts it above the form, aligned with it. */
  backLinkPosition?: "page" | "form";
  /** Compact card-style form, without the full-screen page chrome. */
  compact?: boolean;
  /** Extra classes for the form column (width, spacing, text colours). */
  class?: string;
  /** Wrap the form in a bordered card. Off by default so it blends into the page. */
  card?: boolean;
  /** `top` anchors the form near the top so switching views grows downward instead of shifting both ways. */
  align?: "center" | "top";
  /** Replaces the default blurred blobs behind the form. `false` removes them. */
  background?: JSX.Element | false;
  /** Replaces the default icon above the title. `false` removes it. Hidden in compact mode unless set. */
  icon?: JSX.Element | false;
  /** Swap the inputs and buttons for your own design-system components. */
  components?: Partial<AuthUIComponents>;
}

export interface AuthViewLabels {
  title: string;
  subtitle: string;
  toggleLabel: string;
  toggleAction: string;
}

const viewConfig = {
  signin: {
    title: "welcome",
    subtitle: "welcomeDescription",
    toggleLabel: "newUser",
    toggleAction: "register",
    toggleTo: "signup" as const,
  },
  signup: {
    title: "create",
    subtitle: "createDescription",
    toggleLabel: "existingUser",
    toggleAction: "login",
    toggleTo: "signin" as const,
  },
  "forgot-password": {
    title: "recovery",
    subtitle: "recoveryDescription",
    toggleLabel: "remember",
    toggleAction: "return",
    toggleTo: "signin" as const,
  },
} as const;

const DefaultIcon = () => (
  <div class="mx-auto mb-4 grid size-12 place-items-center rounded-xl bg-primary/15 text-primary">
    <Key size={22} />
  </div>
);

export function ModernAuth(props: ModernAuthProps) {
  return (
    <AuthUIProvider
      locale={props.locale}
      compact={props.compact}
      components={props.components}
    >
      <ModernAuthView {...props} />
    </AuthUIProvider>
  );
}

function ModernAuthView(props: ModernAuthProps) {
  const ui = useAuthUI();
  const [view, setView] = createSignal<AuthView>(
    untrack(() => props.initialView ?? "signin"),
  );

  const label = (view: AuthView, key: keyof AuthViewLabels) =>
    props.labels?.[view]?.[key] ?? ui.text[viewConfig[view][key]];

  const signupSuccess = async (message?: string) => {
    setView("signin");
    await props.onSignUpSuccess?.(message);
  };

  return (
    <AuthLayout
      as={props.as}
      backLink={props.backLinkPosition === "form" ? undefined : props.backLink}
      background={props.background}
      align={props.align}
    >
      <div
        class={`w-full ${ui.compact ? "max-w-96" : "max-w-md"} z-10 flex flex-col ${props.card ? "rounded-xl border border-border bg-card/40 p-6 sm:p-8" : ""} ${props.class ?? ""}`}
      >
        {props.backLinkPosition === "form" && props.backLink && (
          <div class="mb-4 flex justify-start">{props.backLink}</div>
        )}
        <div class="text-center">
          {(props.icon ?? (ui.compact ? false : <DefaultIcon />)) || null}
        </div>
        <AnimatedHeight>
          <ViewTransition value={view()}>
            {(v) => (
              <>
                <Heading
                  compact={ui.compact}
                  title={label(v, "title")}
                  subtitle={label(v, "subtitle")}
                />

                {v === "signin" && (
                  <ModernSignIn
                    preview={props.preview}
                    onSuccess={props.onLoginSuccess}
                    onFailed={props.onFailed}
                    forgotPasswordRedirect={() => setView("forgot-password")}
                    signUpRedirect={() => setView("signup")}
                    providers={props.providers}
                  />
                )}

                {v === "signup" &&
                  (props.legalDocumentsState === "loading" ? (
                    <p
                      role="status"
                      class="flex items-center justify-center gap-2 py-6 text-sm text-muted-foreground"
                    >
                      <Loader2 class="size-4 animate-spin" />
                      {ui.locale === "en"
                        ? "Loading legal documents…"
                        : "Carregando documentos…"}
                    </p>
                  ) : props.legalDocumentsState === "error" ? (
                    <div class="space-y-3 rounded-xl border border-border bg-card p-4 text-center">
                      <p role="alert" class="text-sm text-muted-foreground">
                        {ui.locale === "en"
                          ? "Could not load the legal documents."
                          : "Não foi possível carregar os documentos."}
                      </p>
                      <Button
                        variant="outline"
                        onClick={() => void props.onLegalDocumentsChanged?.()}
                      >
                        {ui.text.retry}
                      </Button>
                    </div>
                  ) : (
                    <ModernSignUp
                      preview={props.preview}
                      legalDocuments={props.legalDocuments}
                      onVersionOutdated={props.onLegalDocumentsChanged}
                      onSuccess={signupSuccess}
                      onFailed={props.onFailed}
                      signInRedirect={() => setView("signin")}
                    />
                  ))}

                {v === "forgot-password" && (
                  <ModernForgotPassword
                    preview={props.preview}
                    onFailed={props.onFailed}
                    signInRedirect={() => setView("signin")}
                  />
                )}

                <div
                  class={
                    ui.compact
                      ? "mt-4 text-center text-sm"
                      : "mt-6 text-center text-sm"
                  }
                >
                  <span class="text-muted-foreground">
                    {label(v, "toggleLabel")}{" "}
                  </span>
                  <LinkButton onClick={() => setView(viewConfig[v].toggleTo)}>
                    {label(v, "toggleAction")}
                  </LinkButton>
                </div>
              </>
            )}
          </ViewTransition>
        </AnimatedHeight>
      </div>
    </AuthLayout>
  );
}
