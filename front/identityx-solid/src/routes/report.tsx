import { createFileRoute } from "@tanstack/solid-router";
import { reportProject } from "@trieoh/identityx-api";
import type { ReportReason } from "@trieoh/identityx-api/schemas";
import { Button, InputLabel, Textarea, toast } from "@trieoh/ui-solid";
import { Effect } from "effect";
import { createSignal, Show } from "solid-js";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import Flag from "~icons/lucide/flag";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { PublicPage } from "@/features/admin/shell/PublicPage";
import { httpMessage } from "@/features/admin/shell/errors";
import {
  ReportTargetSelect,
  reportTarget,
} from "@/features/projects/ui/ReportTargetSelect";

export const Route = createFileRoute("/report")({
  component: ReportProjectPage,
});

const REASONS: { value: ReportReason; label: string }[] = [
  { value: "scam", label: "Scam or phishing" },
  { value: "impersonation", label: "Impersonation" },
  { value: "privacy", label: "Privacy or data violation" },
  { value: "illegal_content", label: "Illegal content" },
  { value: "targets_minors", label: "Targets minors" },
  { value: "other", label: "Other" },
];

function ReportProjectPage() {
  const [target, setTarget] = createSignal("");
  const [reason, setReason] = createSignal<ReportReason>("scam");
  const [details, setDetails] = createSignal("");
  const [email, setEmail] = createSignal("");
  const [submitted, setSubmitted] = createSignal(false);
  const [busy, setBusy] = createSignal(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy()) return;
    if (!target()) {
      toast.error("Choose the project or website to report.");
      return;
    }
    if (!details().trim()) return;
    setBusy(true);
    await Effect.runPromise(
      Effect.tryPromise({
        try: () =>
          reportProject({
            ...reportTarget(target()),
            reason: reason(),
            details: details().trim(),
            contact_email: email().trim() || undefined,
          }),
        catch: (err) => httpMessage(err) ?? "Could not submit report.",
      }).pipe(
        Effect.tap(() =>
          Effect.sync(() => {
            setSubmitted(true);
          }),
        ),
        Effect.catch((msg) =>
          Effect.sync(() => {
            toast.error(msg);
          }),
        ),
      ),
    );
    setBusy(false);
  }

  return (
    <PublicPage
      seed="report"
      title="Report a project"
      description="Report abuse, phishing, or legal violations. No account is required."
    >
      <Show
        when={!submitted()}
        fallback={
          <div
            role="status"
            class="flex flex-col items-center gap-4 rounded-2xl border border-border bg-card px-6 py-12 text-center"
          >
            <span
              aria-hidden="true"
              class="grid size-12 place-items-center rounded-full bg-success/10 text-success"
            >
              <CheckCircle2 class="size-6" />
            </span>
            <div class="max-w-sm space-y-1">
              <h2 class="font-heading text-base font-semibold tracking-tight">
                Report received
              </h2>
              <p class="text-[13px] leading-relaxed text-muted-foreground">
                Thank you. If the reported project is hosted on IdentityX, our
                team will review it.
              </p>
            </div>
          </div>
        }
      >
        <form
          onSubmit={submit}
          class="overflow-hidden rounded-2xl border border-border bg-card text-sm"
        >
          <div class="grid gap-4 p-4 sm:grid-cols-2 sm:p-6">
            <ReportTargetSelect value={target()} onChange={setTarget} />
            <AccessSelect
              caption="Reason"
              aria-label="Report reason"
              placeholder="Choose a reason"
              searchable={false}
              options={REASONS}
              value={reason()}
              onChange={(val) => setReason(val as ReportReason)}
            />
            <div class="space-y-1.5 sm:col-span-2">
              <label
                for="report-details"
                class="text-xs font-medium text-muted-foreground"
              >
                What happened
                <span aria-hidden="true" class="ml-0.5 text-destructive">
                  *
                </span>
              </label>
              <Textarea
                id="report-details"
                name="details"
                required
                rows={6}
                maxlength={4000}
                showCount={false}
                value={details()}
                onInput={(e) => setDetails(e.currentTarget.value)}
                placeholder="Describe what you saw, with links if you have them."
                class="border-border bg-muted/40 px-3.5 py-3 text-sm focus:border-accent/70 focus-visible:ring-0"
              />
            </div>
            <InputLabel
              {...accessInput}
              class="sm:col-span-2"
              type="email"
              name="contact_email"
              label="Your email (optional)"
              hint="So we can ask for more details."
              value={email()}
              onInput={(e) => setEmail(e.currentTarget.value)}
            />
          </div>

          <div class="flex items-center justify-end border-t border-border bg-background/30 px-4 py-3 sm:px-6">
            <Button type="submit" class="max-sm:w-full" disabled={busy()}>
              <Flag class="size-3.5" aria-hidden="true" />
              {busy() ? "Submitting…" : "Submit report"}
            </Button>
          </div>
        </form>
      </Show>
    </PublicPage>
  );
}
