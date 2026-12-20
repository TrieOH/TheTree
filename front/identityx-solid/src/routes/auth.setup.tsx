import { createFileRoute, Link } from "@tanstack/solid-router"
import { AuthLayout, FormInput, Heading, useAuth } from "@trieoh/identityx-sdk-ts-solid"
import { Button, buttonVariants, cn } from "@trieoh/ui-solid"
import { createSignal, onSettled, Show } from "solid-js"
import ArrowRight from "~icons/lucide/arrow-right"
import ArrowLeft from "~icons/lucide/arrow-left"
import { Mark } from "@/features/home/Brand"
import { AuthBackground } from "@/features/auth/Background"
import { appQueryClient } from "@/shared/lib/query-client"

export const Route = createFileRoute("/auth/setup")({ component: SetupPage })
function SetupPage() {
  const { auth, isAuthenticated } = useAuth()
  const navigate = Route.useNavigate()
  const search = Route.useSearch()
  const [status, setStatus] = createSignal<"checking" | "ready" | "failed">("checking")
  const [busy, setBusy] = createSignal(false)
  const [error, setError] = createSignal("")
  const destination = () => search().redirect ?? "/admin/projects"
  function leave(signedIn: boolean) {
    return signedIn ? navigate({ href: destination(), replace: true }) : navigate({ to: "/auth", search: { redirect: destination() }, replace: true })
  }
  async function check() {
    setStatus("checking")
    try {
      const result = await auth.isSetupDone()
      if (result.success) setStatus("ready")
      else if (result.code === 409) await leave(isAuthenticated())
      else setStatus("failed")
    } catch { setStatus("failed") }
  }
  onSettled(() => void check())
  const [email, setEmail] = createSignal("")
  const [password, setPassword] = createSignal("")
  const [repeat, setRepeat] = createSignal("")
  const emailError = () => touched() && !/^\S+@\S+\.\S+$/.test(email().trim()) ? "Enter a valid email address." : ""
  const passwordError = () => touched() && (password().length < 8 || password().length > 72) ? "Use 8 to 72 characters." : ""
  const repeatError = () => (touched() || repeat()) && repeat() !== password() ? "Passwords do not match." : ""
  const [touched, setTouched] = createSignal(false)
  async function submit(_form: HTMLFormElement) {
    if (busy()) return
    setTouched(true)
    if (emailError() || passwordError() || repeatError()) return
    setError(""); setBusy(true)
    try {
      const result = await auth.setup(email().trim(), password())
      if (result.success) { appQueryClient.clear(); await leave(true) }
      else if (result.code === 409) await check()
      else setError(result.message || "Could not create your account.")
    } catch { setError("Could not reach IdentityX. Please try again.") }
    finally { setBusy(false) }
  }
  return <AuthLayout as="div" align="top" background={<AuthBackground />}>
    <div class="z-10 flex w-full max-w-md flex-col">
      <div class="mb-4 flex justify-start">
        <Link to="/" class={cn(buttonVariants({ variant: "ghost", size: "sm" }), "-ml-2 text-muted-foreground")}><ArrowLeft width={16} height={16} aria-hidden="true" /> Back</Link>
      </div>
      <div class="mb-4 flex justify-center text-foreground"><Mark class="h-9 w-auto" /></div>
      <Show when={status() === "ready"} fallback={
        <Show when={status() === "failed"} fallback={<div role="status" aria-label="Checking setup" class="space-y-4"><div class="mx-auto h-8 w-2/3 animate-pulse rounded-md bg-muted/60" /><div class="mx-auto h-4 w-1/2 animate-pulse rounded-md bg-muted/40" /><div class="h-13 animate-pulse rounded-md bg-muted/40" /><div class="h-13 animate-pulse rounded-md bg-muted/40" /></div>}>
          <div class="space-y-4 text-center"><p role="alert" class="text-sm text-muted-foreground">Could not check setup status.</p><Button onClick={check}>Try again</Button></div>
        </Show>}>
        <Heading compact={false} title="Create your admin account" subtitle="Use this account to manage your workspace and invite your team." />
        <form class="space-y-4" novalidate onSubmit={event => { event.preventDefault(); void submit(event.currentTarget) }}>
          <FormInput label="Admin email" name="email" type="email" autocomplete="email" value={email()} error={emailError()} onInput={e => setEmail(e.currentTarget.value)} />
          <FormInput label="Password" name="password" type="password" autocomplete="new-password" value={password()} error={passwordError()} onInput={e => setPassword(e.currentTarget.value)} />
          <p class="px-1 text-xs text-muted-foreground">Use 8 to 72 characters.</p>
          <FormInput label="Confirm password" name="repeat" type="password" autocomplete="new-password" value={repeat()} error={repeatError()} onInput={e => setRepeat(e.currentTarget.value)} />
          <Show when={error()}><p role="alert" class="text-sm text-destructive">{error()}</p></Show>
          <Button type="submit" class="flex h-11 w-full items-center justify-center gap-2" disabled={busy()}>{busy() ? "Creating account…" : "Create admin account"}<ArrowRight class="size-4" /></Button>
        </form>
      </Show>
    </div>
  </AuthLayout>
}
