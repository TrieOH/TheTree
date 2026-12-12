import { createSignal, onSettled } from "solid-js";
import { useAuth } from "../../AuthProvider";
import { useAuthUI, Heading, Button } from "./Shared";
import { Loader2, CheckCircle2, XCircle, ArrowRight } from "./Shared/Icons";

export interface ModernVerifyEmailProps {
  token: string;
  onSuccess?: (message?: string) => Promise<void>;
  onFailed?: (message: string, trace?: string[]) => Promise<void>;
}

export function ModernVerifyEmail(props: ModernVerifyEmailProps) {
  const ui = useAuthUI();
  const { auth } = useAuth();
  const [status, setStatus] = createSignal<"loading" | "success" | "error">(
    "loading",
  );
  const [message, setMessage] = createSignal(ui.text.verifyingEmail);

  const verify = async () => {
    setStatus("loading");
    setMessage(ui.text.verifyingEmail);
    try {
      const result = await auth.verifyEmail(props.token);
      if (result.success) {
        setStatus("success");
        setMessage(ui.text.verified);
        await props.onSuccess?.(result.message);
      } else {
        setStatus("error");
        setMessage(result.message || ui.text.verifyFailed);
        await props.onFailed?.(result.message, result.trace);
      }
    } catch {
      setStatus("error");
      setMessage(ui.text.unexpected);
    }
  };

  onSettled(() => {
    if (props.token) {
      void verify();
    } else {
      setStatus("error");
      setMessage(ui.text.invalidToken);
    }
  });

  return (
    <div class="text-center flex flex-col items-center gap-6">
      {status() === "loading" && (
        <div class="w-16 h-16 rounded-full bg-primary/10 flex items-center justify-center text-primary">
          <Loader2 class="w-8 h-8 animate-spin" />
        </div>
      )}

      {status() === "success" && (
        <div class="w-16 h-16 rounded-full bg-emerald-500/10 flex items-center justify-center text-emerald-600">
          <CheckCircle2 class="w-8 h-8" />
        </div>
      )}

      {status() === "error" && (
        <div class="w-16 h-16 rounded-full bg-destructive/10 flex items-center justify-center text-destructive">
          <XCircle class="w-8 h-8" />
        </div>
      )}

      <div class="space-y-2">
        <Heading
          compact={ui.compact}
          subtitle={message()}
          title={
            status() === "loading"
              ? ui.text.verifying
              : status() === "success"
                ? ui.text.success
                : ui.text.error
          }
        />
      </div>

      {status() === "error" && (
        <Button
          onClick={verify}
          class="w-full mt-2 flex items-center justify-center gap-2"
        >
          {ui.text.retry}
          <ArrowRight class="w-4 h-4" />
        </Button>
      )}
    </div>
  );
}
