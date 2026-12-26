import { Checkbox } from "@trieoh/ui-solid/auth";
import { createSignal } from "solid-js";
import { useAuth } from "../../AuthProvider";
import { useAuthUI, Button, FormInput, LinkButton } from "./Shared";
import { ArrowRight, Loader2 } from "./Shared/Icons";

export interface ModernResetPasswordProps {
  token: string;
  revokeApiKeysLabel?: string;
  onSuccess?: (message?: string) => Promise<void>;
  onFailed?: (message: string, trace?: string[]) => Promise<void>;
  signInRedirect?: () => void;
}

export function ModernResetPassword(props: ModernResetPasswordProps) {
  const ui = useAuthUI();
  const { auth } = useAuth();
  const [password, setPassword] = createSignal("");
  const [revoke, setRevoke] = createSignal(false);
  const [confirm, setConfirm] = createSignal("");
  const [error, setError] = createSignal("");
  const [loading, setLoading] = createSignal(false);
  const [success, setSuccess] = createSignal(false);

  const submit = async (e: SubmitEvent) => {
    e.preventDefault();
    if (password().length < 8 || password() !== confirm()) {
      return setError(ui.text.invalidPassword);
    }
    setError("");
    setLoading(true);
    try {
      const result = await auth.resetPassword(props.token, password(), {
        revokeApiKeys: revoke(),
      });
      if (result.success) {
        setSuccess(true);
        await props.onSuccess?.(result.message);
      } else {
        await props.onFailed?.(result.message, result.trace);
      }
    } catch {
      await props.onFailed?.(ui.text.unexpected);
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <form onSubmit={submit} class={ui.compact ? "space-y-3" : "space-y-4"}>
        {success() && (
          <p role="status" class="text-sm text-muted-foreground">
            {ui.text.resetDone}
          </p>
        )}

        <div class="space-y-1">
          <FormInput
            label={ui.text.newPassword}
            name="newPassword"
            type="password"
            autocomplete="new-password"
            value={password()}
            onInput={(e) => setPassword(e.currentTarget.value)}
          />
        </div>
        <div class="space-y-1">
          <FormInput
            label={ui.text.confirmPassword}
            name="confirmPassword"
            type="password"
            autocomplete="new-password"
            error={error()}
            value={confirm()}
            onInput={(e) => setConfirm(e.currentTarget.value)}
          />
        </div>

        {props.revokeApiKeysLabel && (
          <Checkbox
            variant="plain"
            position="left"
            alignment="start"
            label={props.revokeApiKeysLabel}
            checked={revoke()}
            onChange={setRevoke}
            disabled={loading() || success()}
          />
        )}
        <Button
          type="submit"
          disabled={loading() || success()}
          class="w-full flex items-center justify-center gap-2"
        >
          {loading() ? (
            <Loader2 class="w-5 h-5 animate-spin" />
          ) : (
            <>
              {ui.text.reset}
              <ArrowRight class="w-4 h-4" />
            </>
          )}
        </Button>
      </form>

      {props.signInRedirect && (
        <div class="mt-6 text-center">
          <LinkButton tone="muted" onClick={props.signInRedirect}>
            {ui.text.back}
          </LinkButton>
        </div>
      )}
    </>
  );
}
