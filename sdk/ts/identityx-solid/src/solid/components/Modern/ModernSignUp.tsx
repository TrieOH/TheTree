import type { ModernAuthProps } from "./ModernAuth";
import { createSignal } from "solid-js";
import { useAuth } from "../../AuthProvider";
import { Button, FormInput, EmailSummary, useAuthUI } from "./Shared";
import { ArrowRight, Loader2 } from "./Shared/Icons";

export interface ModernSignUpProps {
  preview?: ModernAuthProps["preview"];
  onSuccess?: (message?: string) => Promise<void>;
  onFailed?: (message: string, trace?: string[]) => Promise<void>;
  signInRedirect?: () => void;
}

export function ModernSignUp(props: ModernSignUpProps) {
  const ui = useAuthUI();
  const [confirmedEmail, setConfirmedEmail] = createSignal(false);
  const firstStep = () => ui.compact && !confirmedEmail();
  const editEmail = () => {
    setPassword("");
    setConfirm("");
    setPasswordError("");
    setConfirmError("");
    setConfirmedEmail(false);
  };
  const { auth } = useAuth();
  const [email, setEmail] = createSignal("");
  const [password, setPassword] = createSignal("");
  const [confirm, setConfirm] = createSignal("");
  const [emailError, setEmailError] = createSignal("");
  const [passwordError, setPasswordError] = createSignal("");
  const [confirmError, setConfirmError] = createSignal("");
  const [loading, setLoading] = createSignal(false);

  const submit = async (event: SubmitEvent) => {
    event.preventDefault();
    if (loading()) return;
    setEmailError(email() ? "" : ui.text.emailInvalid);
    if (firstStep()) {
      if (email()) setConfirmedEmail(true);
      return;
    }
    setPasswordError(password().length >= 8 ? "" : ui.text.minPassword);
    setConfirmError(password() === confirm() ? "" : ui.text.mismatch);
    if (!email() || password().length < 8 || password() !== confirm()) {
      return;
    }
    if (props.preview) return props.preview("signup");
    setLoading(true);
    try {
      const result = await auth.register(email(), password());
      if (result.success) await props.onSuccess?.(result.message);
      else await props.onFailed?.(result.message, result.trace);
    } catch {
      await props.onFailed?.(ui.text.unexpected);
    } finally {
      setLoading(false);
    }
  };

  return (
    <form onSubmit={submit} class={ui.compact ? "space-y-3" : "space-y-4"}>
      {ui.compact && confirmedEmail() ? (
        <EmailSummary email={email()} onEdit={editEmail} />
      ) : (
        <div class="space-y-1">
          <FormInput
            label={ui.text.email}
            name="email"
            type="email"
            autocomplete={props.preview ? "off" : "email"}
            value={email()}
            error={emailError()}
            onInput={(e) => setEmail(e.currentTarget.value)}
          />
        </div>
      )}
      {!firstStep() && (
        <>
          <div class="space-y-1">
            <FormInput
              label={ui.text.password}
              name="password"
              type="password"
              autocomplete="new-password"
              value={password()}
              error={passwordError()}
              onInput={(e) => setPassword(e.currentTarget.value)}
            />
          </div>
          <div class="space-y-1">
            <FormInput
              label={ui.text.confirmPassword}
              name="confirmPassword"
              type="password"
              autocomplete="new-password"
              value={confirm()}
              error={confirmError()}
              onInput={(e) => setConfirm(e.currentTarget.value)}
            />
          </div>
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
            {firstStep() ? ui.text.continue : ui.text.signUp}
            <ArrowRight class="w-4 h-4" />
          </>
        )}
      </Button>
    </form>
  );
}
