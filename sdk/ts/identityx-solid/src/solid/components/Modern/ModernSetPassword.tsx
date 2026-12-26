import { createSignal, Show } from "solid-js";
import { useAuth } from "../../AuthProvider";
import { useAuthUI, Button, FormInput, FormError } from "./Shared";
import { ArrowRight, Loader2, LogOut } from "./Shared/Icons";
import { LegalConsent, legalDocumentsChanged } from "./Shared/LegalConsent";
import type { SignUpLegalDocument } from "./ModernSignUp";

export interface ModernSetPasswordProps {
  legalDocuments?: SignUpLegalDocument[];
  onVersionOutdated?: () => Promise<void> | void;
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
  const [accepted, setAccepted] = createSignal<Record<string, boolean>>({});
  const [error, setError] = createSignal("");
  const [loading, setLoading] = createSignal(false);

  const submit = async (e: SubmitEvent) => {
    e.preventDefault();
    if (loading()) return;
    if (password().length < 8) return setError(ui.text.minPassword);
    if (password().length > 72) return setError(ui.text.passwordHint);
    if (password() !== confirm()) return setError(ui.text.mismatch);
    const docs = props.legalDocuments ?? [];
    const missingDoc = docs.find((d) => !accepted()[d.document + ":" + d.version]);
    if (missingDoc) {
      return setError(`${ui.text.acceptDocument} ${missingDoc.label}.`);
    }
    setError("");
    setLoading(true);
    try {
      const payload = docs.length
        ? docs.map((d) => ({
            document: d.document,
            version: d.version,
            accepted: Boolean(accepted()[d.document + ":" + d.version]),
            ...(d.language ? { language: d.language } : {}),
          }))
        : undefined;
      const result = await auth.setPassword(password(), payload);
      if (result.success) await props.onSuccess?.(result.message);
      else {
        if (legalDocumentsChanged(result)) {
          setAccepted({});
          await props.onVersionOutdated?.();
          setError(ui.text.documentsUpdated);
          // Said next to the checkboxes. Without any, the app says why.
          if (props.legalDocuments?.length) return;
        }
        await props.onFailed?.(result.message, result.trace);
      }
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
        <LegalConsent
          documents={props.legalDocuments}
          accepted={accepted()}
          onToggle={(document, checked) =>
            setAccepted((prev) => ({ ...prev, [document]: checked }))
          }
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
