import type { ModernAuthProps } from "./ModernAuth";
import { createSignal } from "solid-js";
import { useAuth } from "../../AuthProvider";
import { useAuthUI, Button, FormInput } from "./Shared";
import { ArrowRight, Loader2 } from "./Shared/Icons";

export interface ModernForgotPasswordProps {
  preview?: ModernAuthProps["preview"];
  onSuccess?: (message?: string) => Promise<void>;
  onFailed?: (message: string, trace?: string[]) => Promise<void>;
  signInRedirect?: () => void;
}

export function ModernForgotPassword(props: ModernForgotPasswordProps) {
  const ui = useAuthUI();
  const { auth } = useAuth();
  const [email, setEmail] = createSignal("");
  const [error, setError] = createSignal("");
  const [loading, setLoading] = createSignal(false);
  const [successMessage, setSuccessMessage] = createSignal("");

  const submit = async (e: SubmitEvent) => {
    e.preventDefault();
    if (!email()) return setError(ui.text.emailRequired);
    setError("");
    if (props.preview) return props.preview("forgot-password");
    setLoading(true);
    try {
      const result = await auth.sendForgotPassword(email());
      if (result.success) {
        setSuccessMessage(ui.text.linkSent);
        await props.onSuccess?.(result.message);
      } else await props.onFailed?.(result.message, result.trace);
    } catch {
      await props.onFailed?.(ui.text.unexpected);
    } finally {
      setLoading(false);
    }
  };

  return (
    <form onSubmit={submit} class={ui.compact ? "space-y-3" : "space-y-4"}>
      {successMessage() && (
        <p role="status" class="text-sm text-muted-foreground">
          {successMessage()}
        </p>
      )}

      <div class="space-y-1">
        <FormInput
          label={ui.text.email}
          name="email"
          type="email"
          autocomplete={props.preview ? "off" : "email"}
          value={email()}
          error={error()}
          onInput={(e) => setEmail(e.currentTarget.value)}
        />
      </div>

      <Button
        type="submit"
        disabled={loading() || !!successMessage()}
        class="w-full flex items-center justify-center gap-2"
      >
        {loading() ? (
          <Loader2 class="w-5 h-5 animate-spin" />
        ) : (
          <>
            {ui.text.sendLink}
            <ArrowRight class="w-4 h-4" />
          </>
        )}
      </Button>
    </form>
  );
}
