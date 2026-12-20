import { Link } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import { getMyDataExport, postDeactivate } from "@trieoh/identityx-api";
import { Switch, Button, toast } from "@trieoh/ui-solid";
import { createMemo, createSignal, For, Show } from "solid-js";
import Eye from "~icons/lucide/eye";
import Download from "~icons/lucide/download";
import Alert from "~icons/lucide/triangle-alert";
import { organizationsQueryOptions } from "@/features/organizations/api";
import { projectsQueryOptions } from "@/features/projects/api";
import { Field, SettingsForm } from "@/features/admin/shell/Settings";
import { signedOut } from "../api/session";
import { useAccountProfile } from "../api/profile";

export function Privacy() {
  const { auth } = useAuth();
  const projects = useQuery(() => projectsQueryOptions());
  const organizations = useQuery(() => organizationsQueryOptions());
  const personal = createMemo(() =>
    projects().data?.filter(
      (p) => p.owner_id === auth.profile()?.id && !p.organization_id,
    ),
  );
  const owner = () => organizations().data?.some((org) => org.role === "owner");
  const [downloading, setDownloading] = createSignal(false);
  async function download() {
    if (downloading()) return;
    setDownloading(true);
    try {
      const r = await getMyDataExport();
      if (r.status !== 200) throw r;
      const url = URL.createObjectURL(
        new Blob([JSON.stringify(r.data)], { type: "application/json" }),
      );
      const link = document.createElement("a");
      link.href = url;
      link.download = "identityx-data.json";
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } finally {
      setDownloading(false);
    }
  }
  async function deactivate(data: FormData) {
    const owned = personal();
    if (!owned) return;
    const names = owned.map((project) => String(data.get(project.id)));
    if (owned.some((project, i) => project.name !== names[i])) {
      toast.error("Enter every project name exactly.");
      return;
    }
    if (!confirm("Deactivate your account now?")) return;
    await postDeactivate({ confirm_project_names: names });
    signedOut();
  }
  return (
    <>
      <Visibility />
      <section class="ix-setting-row flex-wrap rounded-2xl border border-border bg-card">
        <Download class="size-5 text-muted-foreground" />
        <div class="min-w-36 flex-1">
          <h2 class="font-semibold">Export my data</h2>
          <p class="mt-1 text-xs text-muted-foreground">
            Includes your profile, linked logins, memberships, accepted terms
            and notifications.
          </p>
        </div>
        <Button
          disabled={downloading()}
          variant="outline"
          class="max-sm:w-full"
          onClick={() =>
            void download().catch(() =>
              toast.error("Could not download account data."),
            )
          }
        >
          {downloading() ? "Preparing…" : "Download JSON"}
        </Button>
      </section>
      <Show
        when={organizations().data && personal()}
        fallback={
          <p>
            {projects().isError || organizations().isError
              ? "Unable to verify ownership."
              : "Checking ownership…"}
          </p>
        }
      >
        {(items) => (
          <Show
            when={!owner()}
            fallback={
              <div class="ix-setting-row rounded-2xl border border-border bg-card">
                <Alert class="size-5 text-muted-foreground" />
                <div>
                  <h2 class="font-semibold">Deactivate account</h2>
                  <p class="mt-1 text-xs leading-relaxed text-muted-foreground">
                    Transfer ownership of your organizations before deactivating
                    your account.
                  </p>
                </div>
              </div>
            }
          >
            <SettingsForm
              title="Deactivate account"
              action="Deactivate account"
              danger
              onSave={deactivate}
            >
              <p>
                Sign in within 30 days to reactivate your account. After that,
                deletion is permanent.
              </p>
              <For each={items()}>
                {(project) => (
                  <Field
                    name={project.id}
                    label={"Retype “" + project.name + "”"}
                    required
                  />
                )}
              </For>
            </SettingsForm>
          </Show>
        )}
      </Show>
    </>
  );
}
function Visibility() {
  const { query, setVisibility } = useAccountProfile();
  const [saving, setSaving] = createSignal(false);
  // Holds the edit while the request runs so the bound `checked` never snaps back mid-save.
  const [draft, setDraft] = createSignal<boolean>();
  async function save(visible: boolean) {
    if (saving()) return;
    setDraft(visible);
    setSaving(true);
    try {
      await setVisibility(visible);
      toast.success("Profile visibility updated.");
    } catch {
      toast.error("Could not update profile visibility.");
    } finally {
      setSaving(false);
      setDraft(undefined);
    }
  }
  return (
    <Show
      when={query().data}
      fallback={
        query().isError
          ? "Could not load visibility."
          : "Loading privacy settings…"
      }
    >
      {(data) => (
        <section class="ix-setting-row rounded-2xl border border-border bg-card">
          <Eye class="size-5 text-muted-foreground" />
          <div class="min-w-0 flex-1">
            <h2 class="font-semibold">Profile visibility</h2>
            <p class="mt-1 text-xs leading-relaxed text-muted-foreground">
              {data().visibility === "public"
                ? "Anyone with your link can view your profile."
                : "Your profile is hidden from the public."}
            </p>
            <Show when={data().visibility === "public" && data().handle}>
              {(handle) => (
                <Link
                  to="/user/$handle"
                  params={{ handle: handle() }}
                  class="mt-2 inline-block text-xs text-accent hover:underline"
                >
                  View public profile ↗
                </Link>
              )}
            </Show>
          </div>
          <Switch
            aria-label="Public profile"
            checked={draft() ?? data().visibility === "public"}
            disabled={saving()}
            onChange={save}
          />
        </section>
      )}
    </Show>
  );
}
