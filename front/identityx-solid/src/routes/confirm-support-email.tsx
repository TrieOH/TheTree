import { createFileRoute, Link } from "@tanstack/solid-router";
import { confirmSupportEmail } from "@trieoh/identityx-api";
import { Heading } from "@trieoh/identityx-sdk-ts-solid";
import { buttonVariants, cn } from "@trieoh/ui-solid";
import { createEffect, createSignal, Show } from "solid-js";
import ArrowRight from "~icons/lucide/arrow-right";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import Loader2 from "~icons/lucide/loader-2";
import XCircle from "~icons/lucide/x-circle";
import { AuthActionShell } from "@/features/auth/ui/ActionShell";
import { httpMessage } from "@/features/admin/shell/errors";

export const Route = createFileRoute("/confirm-support-email")({
  component: ConfirmSupportEmailPage,
});

function errorMessageForProblem(err: unknown): string {
  const payload =
    err && typeof err === "object"
      ? ((err as { data?: { type?: string }; type?: string }).data ??
        (err as { type?: string }))
      : undefined;
  const type = typeof payload?.type === "string" ? payload.type : "";
  if (type.includes("action-token-expired")) {
    return "This confirmation link has expired (links are valid for 48 hours). Request a new confirmation email from your project settings.";
  }
  if (type.includes("action-token-used")) {
    return "This confirmation link has already been used.";
  }
  if (type.includes("action-token-invalid")) {
    return "This confirmation link is invalid. Request a new confirmation email from your project settings.";
  }
  return httpMessage(err) ?? "Could not confirm this support email address.";
}

const TITLES = {
  loading: "Confirming support email…",
  success: "Support email confirmed",
  error: "Confirmation failed",
};

function ConfirmSupportEmailPage() {
  const [status, setStatus] = createSignal<"loading" | "success" | "error">(
    "loading",
  );
  const [errorText, setErrorText] = createSignal("");

  let started = false;
  createEffect(
    () => true,
    () => {
      if (started) return;
      started = true;
      const params = new URLSearchParams(window.location.search);
      const token = params.get("token")?.trim();
      if (window.location.search) {
        window.history.replaceState({}, "", window.location.pathname);
      }
      if (!token) {
        setErrorText(
          "Missing confirmation token. Open the link from your email again.",
        );
        setStatus("error");
        return;
      }

      void confirmSupportEmail({ token })
        .then((res) => {
          if (res.status === 204) {
            setStatus("success");
          } else {
            setErrorText(errorMessageForProblem(res));
            setStatus("error");
          }
        })
        .catch((err) => {
          setErrorText(errorMessageForProblem(err));
          setStatus("error");
        });
    },
  );

  return (
    <main id="main-content" lang="en" class="ix bg-background text-foreground">
      <AuthActionShell>
        {/* Same shape as the SDK's verify-email screen. */}
        <div
          role="status"
          class="flex flex-col items-center gap-6 text-center"
        >
          <span
            aria-hidden="true"
            class={cn(
              "grid size-16 place-items-center rounded-full",
              status() === "loading" && "bg-accent/10 text-accent",
              status() === "success" && "bg-success/10 text-success",
              status() === "error" && "bg-destructive/10 text-destructive",
            )}
          >
            <Show when={status() === "loading"}>
              <Loader2 class="size-8 motion-safe:animate-spin" />
            </Show>
            <Show when={status() === "success"}>
              <CheckCircle2 class="size-8" />
            </Show>
            <Show when={status() === "error"}>
              <XCircle class="size-8" />
            </Show>
          </span>

          <Heading
            compact={false}
            title={TITLES[status()]}
            subtitle={
              status() === "loading"
                ? "This takes only a moment."
                : status() === "success"
                  ? "Your project’s support address is verified. You can close this page or return to the console."
                  : errorText()
            }
          />
        </div>

        <Show when={status() !== "loading"}>
          <Link
            to="/admin/projects"
            class={cn(
              buttonVariants({
                variant: status() === "success" ? "default" : "outline",
              }),
              "min-h-11 w-full",
            )}
          >
            {status() === "success" ? "Open console" : "Go to console"}
            <ArrowRight class="size-4" aria-hidden="true" />
          </Link>
        </Show>
      </AuthActionShell>
    </main>
  );
}
