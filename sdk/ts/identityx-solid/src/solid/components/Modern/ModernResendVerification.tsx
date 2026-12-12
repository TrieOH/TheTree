import { useAuthUI } from "./Shared/ui";
import { createSignal } from "solid-js";
import { useAuth } from "../../AuthProvider";
import { Button, FormInput } from "./Shared";
export interface ModernResendVerificationProps {
  email?: string;
  onSuccess?: (message?: string) => Promise<void>;
  onFailed?: (message: string, trace?: string[]) => Promise<void>;
}
export function ModernResendVerification(props: ModernResendVerificationProps) {
  const ui = useAuthUI();
  const { auth } = useAuth();
  const [loading, setLoading] = createSignal(false);
  const [sent, setSent] = createSignal(false);
  const [email, setEmail] = createSignal("");
  const [error, setError] = createSignal("");
  const resend = async (event?: SubmitEvent) => {
    event?.preventDefault();
    if (loading()) return;
    const address = props.email ?? email();
    if (!address) return setError(ui.text.emailRequired);
    setError("");
    setLoading(true);
    try {
      const result = await auth.resendVerifyEmail(address);
      if (result.success) {
        setSent(true);
        await props.onSuccess?.(result.message);
      } else await props.onFailed?.(result.message, result.trace);
    } catch {
      await props.onFailed?.(ui.text.resendFailed);
    } finally {
      setLoading(false);
    }
  };
  const label = () =>
    sent() ? ui.text.resent : loading() ? ui.text.sending : ui.text.resend;
  return props.email !== undefined ? (
    <Button onClick={() => void resend()} disabled={loading()}>
      {label()}
    </Button>
  ) : (
    <form onSubmit={resend} class="space-y-4">
      <FormInput
        label={ui.text.email}
        name="email"
        type="email"
        autocomplete="email"
        value={email()}
        error={error()}
        onInput={(event) => {
          setEmail(event.currentTarget.value);
          setSent(false);
        }}
      />
      <Button type="submit" disabled={loading()} class="w-full">
        {label()}
      </Button>
    </form>
  );
}
