import { createFileRoute, Link } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button, InputLabel } from "@trieoh/ui-solid";
import { createSignal, onSettled, Show } from "solid-js";
import ArrowRight from "~icons/lucide/arrow-right";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { AuthBackground } from "@/features/auth/Background";
import { Mark } from "@/features/home/Brand";
import { appQueryClient } from "@/shared/lib/query-client";

export const Route = createFileRoute("/auth/setup")({
  component: SetupPage,
});

function SetupPage() {
  const { auth, isAuthenticated } = useAuth();
  const navigate = Route.useNavigate();
  const search = Route.useSearch();
  const [status, setStatus] = createSignal<"checking" | "ready" | "failed">(
    "checking",
  );
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal("");

  const destination = () => search().redirect ?? "/admin/projects";

  function leave(signedIn: boolean) {
    return signedIn
      ? navigate({ href: destination(), replace: true })
      : navigate({
          to: "/auth",
          search: { redirect: destination() },
          replace: true,
        });
  }

  async function check() {
    setStatus("checking");
    try {
      const result = await auth.isSetupDone();
      if (result.success) {
        setStatus("ready");
      } else if (result.code === 409) {
        await leave(isAuthenticated());
      } else {
        setStatus("failed");
      }
    } catch {
      setStatus("failed");
    }
  }

  onSettled(() => void check());

  async function submit(form: HTMLFormElement) {
    if (busy()) return;
    const fields = new FormData(form);
    const password = String(fields.get("password"));
    if (password !== fields.get("repeat")) {
      setError("Passwords do not match.");
      return;
    }

    setError("");
    setBusy(true);
    try {
      const result = await auth.setup(
        String(fields.get("email")).trim(),
        password,
      );
      if (result.success) {
        appQueryClient.clear();
        await leave(true);
      } else if (result.code === 409) {
        await check();
      } else {
        setError(result.message || "Could not create your account.");
      }
    } catch {
      setError("Could not reach IdentityX. Please try again.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section class="grid min-h-svh place-items-center px-4 py-16">
      <AuthBackground />
      <div class="w-full max-w-105">
        <Link
          to="/"
          class="mb-7 flex items-center justify-center gap-2 font-heading text-xl font-semibold"
        >
          <Mark class="w-7" />
          IdentityX
        </Link>

        <div class="rounded-2xl border border-border bg-card p-6 shadow-xl sm:p-8">
          <Show
            when={status() !== "checking"}
            fallback={<p role="status">Checking setup…</p>}
          >
            <Show
              when={status() === "ready"}
              fallback={
                <div class="space-y-4">
                  <p role="alert">Could not check setup status.</p>
                  <Button onClick={() => void check()}>Try again</Button>
                </div>
              }
            >
              <div class="mb-2 text-xs font-semibold uppercase tracking-widest text-accent">
                Initial setup
              </div>
              <h1 class="font-heading text-2xl font-semibold tracking-tight">
                Create your admin account
              </h1>
              <p class="mt-2 text-sm leading-relaxed text-muted-foreground">
                Use this account to manage your workspace and invite your team.
              </p>

              <form
                class="mt-6 space-y-4"
                onSubmit={(event) => {
                  event.preventDefault();
                  void submit(event.currentTarget);
                }}
              >
                <InputLabel
                  {...accessInput}
                  label="Admin email"
                  name="email"
                  type="email"
                  autocomplete="email"
                  required
                />
                <InputLabel
                  {...accessInput}
                  label="Password"
                  name="password"
                  type="password"
                  minlength={8}
                  maxlength={72}
                  autocomplete="new-password"
                  required
                />
                <p class="text-xs text-muted-foreground">
                  Use 8 to 72 characters.
                </p>
                <InputLabel
                  {...accessInput}
                  label="Confirm password"
                  name="repeat"
                  type="password"
                  autocomplete="new-password"
                  required
                />
                <Show when={error()}>
                  <p role="alert" class="text-sm text-destructive">
                    {error()}
                  </p>
                </Show>
                <Button
                  type="submit"
                  size="lg"
                  class="w-full"
                  disabled={busy()}
                >
                  {busy() ? "Creating account…" : "Create admin account"}
                  <ArrowRight class="size-4" aria-hidden="true" />
                </Button>
              </form>
            </Show>
          </Show>
        </div>

        <Link
          class="mt-6 block text-center text-sm text-muted-foreground hover:text-foreground"
          to="/"
        >
          Back to IdentityX
        </Link>
      </div>
    </section>
  );
}
