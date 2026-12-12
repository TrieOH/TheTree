import type { ModernAuthProps } from "./ModernAuth";
import { createSignal, onSettled, onCleanup } from "solid-js";
import { useAuth } from "../../AuthProvider";
import { useAuthUI } from "./Shared/ui";
import { ViewTransition } from "./Shared/motion";
import {
  EmailSummary,
  FormInput,
  OAuthDivider,
  Button,
  LinkButton,
} from "./Shared";
import { OAuthProviderButton } from "./Shared/OAuthProviderButton";
import type { OAuthProviderI } from "@trieoh/identityx-sdk-ts";
import { ArrowRight, Loader2 } from "./Shared/Icons";

export interface ModernSignInProps {
  preview?: ModernAuthProps["preview"];
  onSuccess?: (message?: string) => Promise<void>;
  onFailed?: (message: string, trace?: string[]) => Promise<void>;
  signUpRedirect?: () => void;
  forgotPasswordRedirect?: () => void;
  providers?: OAuthProviderI[];
}

export function ModernSignIn(props: ModernSignInProps) {
  const { auth } = useAuth();
  const ui = useAuthUI();
  const [email, setEmail] = createSignal("");
  const [password, setPassword] = createSignal("");
  const [emailError, setEmailError] = createSignal("");
  const [passwordError, setPasswordError] = createSignal("");
  const [loading, setLoading] = createSignal(false);
  // Compact mode is email-first: pick a provider or enter the email, then the password.
  const [step, setStep] = createSignal<"email" | "password">("email");
  const emailStep = () => !ui.compact || step() === "email";
  const [oauthLoading, setOauthLoading] = createSignal<OAuthProviderI | null>(
    null,
  );
  const [providers, setProviders] = createSignal<OAuthProviderI[]>(
    props.providers ?? [],
  );

  let cancelled = false;
  onCleanup(() => {
    cancelled = true;
  });
  onSettled(() => {
    if (props.preview || props.providers) return;
    auth
      .getOAuthProviders()
      .then((res) => {
        if (!cancelled && res.success) {
          setProviders(
            res.data
              .map(({ provider }) => provider)
              .filter(
                (provider): provider is OAuthProviderI =>
                  provider === "google" || provider === "github",
              ),
          );
        }
      })
      .catch(() => {});
  });

  const submit = async (event: SubmitEvent) => {
    event.preventDefault();
    if (loading() || oauthLoading()) return;
    setEmailError(email() ? "" : ui.text.emailRequired);
    if (ui.compact && step() === "email") {
      if (email()) setStep("password");
      return;
    }
    setPasswordError(password() ? "" : ui.text.passwordRequired);
    if (!email() || !password()) return;
    if (props.preview) return props.preview("signin");
    setLoading(true);
    try {
      const result = await auth.login(email(), password());
      if (result.success) await props.onSuccess?.(result.message);
      else await props.onFailed?.(result.message, result.trace);
    } catch {
      await props.onFailed?.(ui.text.unexpected);
    } finally {
      setLoading(false);
    }
  };

  const loginWithProvider = async (provider: OAuthProviderI) => {
    if (loading() || oauthLoading()) return;
    if (props.preview) return props.preview(provider);
    setOauthLoading(provider);
    try {
      const result = await auth.loginWithProvider(provider);
      if (result.success && result.data?.url)
        window.location.href = result.data.url;
      else await props.onFailed?.(result.message || ui.text.authFailed);
    } catch {
      await props.onFailed?.(ui.text.unexpected);
    } finally {
      setOauthLoading(null);
    }
  };

  const oauth = () =>
    providers().length > 0 && (
      <>
        {!ui.compact && <OAuthDivider />}
        <div class="flex flex-col gap-2">
          {providers().map((provider) => (
            <OAuthProviderButton
              provider={provider}
              onClick={() => loginWithProvider(provider)}
              isLoading={oauthLoading() === provider}
            />
          ))}
        </div>
        {ui.compact && <OAuthDivider />}
      </>
    );

  const emailField = () => (
    <div class="space-y-1">
      <FormInput
        label={ui.text.email}
        name="email"
        type="email"
        value={email()}
        autocomplete={props.preview ? "off" : "email"}
        error={emailError()}
        onInput={(event) => setEmail(event.currentTarget.value)}
      />
    </div>
  );

  const passwordFields = () => (
    <>
      <div class="space-y-1">
        <FormInput
          label={ui.text.password}
          name="password"
          type="password"
          value={password()}
          autocomplete={props.preview ? "new-password" : "current-password"}
          error={passwordError()}
          onInput={(event) => setPassword(event.currentTarget.value)}
        />
      </div>

      {props.forgotPasswordRedirect && (
        <div class="flex justify-end">
          <LinkButton onClick={props.forgotPasswordRedirect} class="text-xs">
            {ui.text.forgot}
          </LinkButton>
        </div>
      )}
    </>
  );

  return (
    <form onSubmit={submit} class={ui.compact ? "space-y-3" : "space-y-4"}>
      {ui.compact ? (
        <ViewTransition value={step()}>
          {(currentStep) =>
            currentStep === "email" ? (
              <div class="space-y-3">
                {oauth()}
                {emailField()}
              </div>
            ) : (
              <div class="space-y-3">
                <EmailSummary
                  email={email()}
                  onEdit={() => {
                    setPassword("");
                    setPasswordError("");
                    setStep("email");
                  }}
                />
                {passwordFields()}
              </div>
            )
          }
        </ViewTransition>
      ) : (
        <>
          {emailField()}
          {passwordFields()}
        </>
      )}

      <Button
        type="submit"
        disabled={loading()}
        class="w-full flex items-center justify-center gap-2"
      >
        {loading() ? (
          <Loader2 class="w-5 h-5 animate-spin" />
        ) : (
          <>
            {emailStep() && ui.compact ? ui.text.continue : ui.text.signIn}
            <ArrowRight class="w-4 h-4" />
          </>
        )}
      </Button>

      {!ui.compact && oauth()}
    </form>
  );
}
