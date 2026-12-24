import { createSignal, Show } from "solid-js";
import { useAuth } from "../../AuthProvider";
import { useAuthUI, Button, FormError, LinkButton } from "./Shared";
import { Loader2 } from "./Shared/Icons";

export interface ModernConfirmEmailChangeProps {
  /** Token from the confirmation link. */
  token?: string | null;
  onSuccess?: (message?: string) => Promise<void> | void;
  onFailed?: (message: string, trace?: string[]) => Promise<void> | void;
  signInRedirect?: () => void;
}

export function ModernConfirmEmailChange(props: ModernConfirmEmailChangeProps) {
  const ui = useAuthUI();
  const { auth } = useAuth();
  const [loading, setLoading] = createSignal(false);
  const [done, setDone] = createSignal(false);

  const confirm = async () => {
    const token = props.token;
    if (!token || loading()) return;
    setLoading(true);
    try {
      const result = await auth.confirmEmailChange(token);
      if (result.success) {
        setDone(true);
        await props.onSuccess?.(result.message);
      } else await props.onFailed?.(result.message, result.trace);
    } catch {
      await props.onFailed?.(ui.text.unexpected);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div class={ui.compact ? "space-y-3" : "space-y-4"}>
      <Show when={!props.token}>
        <FormError message={ui.text.invalidLink} />
      </Show>
      <Show
        when={!done()}
        fallback={
          <p role="status" class="text-sm text-muted-foreground">
            {ui.text.emailChangeConfirmed}
          </p>
        }
      >
        <Button
          class="w-full flex items-center justify-center gap-2"
          disabled={loading() || !props.token}
          onClick={confirm}
        >
          {loading() ? (
            <Loader2 class="w-5 h-5 animate-spin" />
          ) : (
            ui.text.confirmEmailChangeTitle
          )}
        </Button>
      </Show>
      <Show when={props.signInRedirect}>
        <div class="mt-6 text-center">
          <LinkButton tone="muted" onClick={props.signInRedirect}>
            {ui.text.back}
          </LinkButton>
        </div>
      </Show>
    </div>
  );
}
