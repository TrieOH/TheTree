import { createSignal, Show } from "solid-js";
import { useAuth } from "../../AuthProvider";
import { useAuthUI, Button, FormInput, FormError } from "./Shared";
import { ArrowRight, Loader2, LogOut } from "./Shared/Icons";

export interface ModernSetPasswordProps {
  onSuccess?: (message?: string) => Promise<void> | void;
  onFailed?: (message: string, trace?: string[]) => Promise<void> | void;
  /** Shows a sign-out button; called after the session has been closed. */
  onSignOut?: () => void;
}

/**
 * Lets an account created through social login define a password so it can
 * also sign in with its email.
 */
export function ModernSetPassword(props: ModernSetPasswordProps) {
  const ui = useAuthUI();
  const { auth } = useAuth();
  const [password, setPassword] = createSignal("");
  const [confirm, setConfirm] = createSignal("");
  const [error, setError] = createSignal("");
  const [loading, setLoading] = createSignal(false);

  const submit = async (e: SubmitEvent) => {
    e.preventDefault();
    if (loading()) return;
    if (password().length < 8) return setError(ui.text.minPassword);
    if (password().length > 72) return setError(ui.text.passwordHint);
    if (password() !== confirm()) return setError(ui.text.mismatch);
    setError("");
    setLoading(true);
    try {
      const result = await auth.setPassword(password());
      if (result.success) await props.onSuccess?.(result.message);
      else await props.onFailed?.(result.message, result.trace);
    } catch {
      await props.onFailed?.(ui.text.unexpected);
    } finally {
      setLoading(false);
    }
  };

  const signOut = async () => {
    if (loading()) return;
    await auth.logout({ forceLogout: true });
    props.onSignOut?.();
  };

  return (
    <form onSubmit={submit} class={ui.compact ? "space-y-3" : "space-y-4"}>
      <fieldset class="space-y-4" disabled={loading()}>
        <FormInput
          label={ui.text.newPassword}
          name="password"
          type="password"
          autocomplete="new-password"
          hint={ui.text.passwordHint}
          required
          minlength={8}
          maxlength={72}
          value={password()}
          onInput={(e) => setPassword(e.currentTarget.value)}
        />
        <FormInput
          label={ui.text.confirmPassword}
          name="repeat"
          type="password"
          autocomplete="new-password"
          required
          value={confirm()}
          onInput={(e) => setConfirm(e.currentTarget.value)}
        />
      </fieldset>
      <FormError message={error()} />

      <Button
        type="submit"
        disabled={loading()}
        class="w-full flex items-center justify-center gap-2"
      >
        {loading() ? (
          <Loader2 class="w-5 h-5 animate-spin" />
        ) : (
          <>
            {ui.text.setPasswordAction}
            <ArrowRight class="w-4 h-4" />
          </>
        )}
      </Button>

      <Show when={props.onSignOut}>
        <Button
          variant="outline"
          disabled={loading()}
          onClick={signOut}
          class="w-full flex items-center justify-center gap-2"
        >
          <LogOut class="w-4 h-4" />
          {ui.text.signOutAccount}
        </Button>
      </Show>
    </form>
  );
}
