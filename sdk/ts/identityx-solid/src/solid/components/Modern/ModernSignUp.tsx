import type { ModernAuthProps } from "./ModernAuth";
import { createSignal } from "solid-js";
import { useAuth } from "../../AuthProvider";
import { Button, FormInput, EmailSummary, useAuthUI } from "./Shared";
import { ArrowRight, Loader2 } from "./Shared/Icons";
import { LegalConsent, legalDocumentsChanged } from "./Shared/LegalConsent";

export interface SignUpLegalDocument {
  document: "terms" | "privacy_policy";
  version: string;
  label: string;
  url?: string;
  language?: string;
}

export interface ModernSignUpProps {
  preview?: ModernAuthProps["preview"];
  legalDocuments?: SignUpLegalDocument[];
  onVersionOutdated?: () => Promise<void> | void;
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
  const [legalError, setLegalError] = createSignal("");
  const [accepted, setAccepted] = createSignal<Record<string, boolean>>({});
  const [loading, setLoading] = createSignal(false);

  const toggleDoc = (docKey: string, checked: boolean) => {
    setAccepted((prev) => ({ ...prev, [docKey]: checked }));
    setLegalError("");
  };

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
    const docs = props.legalDocuments ?? [];
    const missingDoc = docs.find((d) => !accepted()[d.document + ":" + d.version]);
    setLegalError(
      missingDoc ? `${ui.text.acceptDocument} ${missingDoc.label}.` : "",
    );
    if (
      !email() ||
      password().length < 8 ||
      password() !== confirm() ||
      missingDoc
    ) {
      return;
    }
    if (props.preview) return props.preview("signup");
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
      const result = await auth.register(email(), password(), payload);
      if (result.success) await props.onSuccess?.(result.message);
      else {
        if (legalDocumentsChanged(result)) {
          setAccepted({});
          await props.onVersionOutdated?.();
          setLegalError(ui.text.documentsUpdated);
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
          <LegalConsent
            documents={props.legalDocuments}
            accepted={accepted()}
            error={legalError()}
            onToggle={toggleDoc}
          />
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
