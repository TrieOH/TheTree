import { Link } from "@tanstack/solid-router";
import { Switch, toast } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import { useAccountProfile } from "../../api/profile";
import { SettingRow } from "../SettingRow";
import Eye from "~icons/lucide/eye";

export function ProfileVisibility() {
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
        query().isError ? "Could not load visibility." : "Loading privacy settings…"
      }
    >
      {(data) => (
        <SettingRow
          icon={<Eye class="size-5" />}
          title="Profile visibility"
          description={
            <>
              {data().visibility === "public"
                ? "Anyone with your link can view your profile."
                : "Your profile is hidden from the public."}
              <Show when={data().visibility === "public" && data().handle}>
                {(handle) => (
                  <Link
                    to="/user/$handle"
                    params={{ handle: handle() }}
                    class="mt-2 block text-xs text-accent hover:underline"
                  >
                    View public profile ↗
                  </Link>
                )}
              </Show>
            </>
          }
        >
          <Switch
            aria-label="Public profile"
            checked={draft() ?? data().visibility === "public"}
            disabled={saving()}
            onChange={save}
          />
        </SettingRow>
      )}
    </Show>
  );
}
