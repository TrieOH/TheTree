import { useNavigate } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Avatar, Button, Dialog, Popover, toast } from "@trieoh/ui-solid";
import { Show, createSignal, onSettled } from "solid-js";
import LogOut from "~icons/lucide/log-out";
import User from "~icons/lucide/user-round-pen";
import { appQueryClient } from "@/shared/lib/query-client";
import {
  type AccountProfile,
  profileDisplayLabel,
  ProfileEditorDialog,
} from "./ProfileEditorDialog";

export function Account() {
  const { auth } = useAuth();
  const navigate = useNavigate();
  const [pending, setPending] = createSignal(false);
  const subject = auth.profile();
  const email = subject?.email || "Account";

  async function logout() {
    setPending(true);
    try {
      const result = await auth.logout();
      if (!result.success) throw new Error();
      appQueryClient.clear();
      await navigate({ to: "/", replace: true });
    } catch {
      toast.error("Could not sign out. Please try again.");
      setPending(false);
    }
  }

  const [editing, setEditing] = createSignal(false);
  const [profile, setProfile] = createSignal<AccountProfile>();
  const [failed, setFailed] = createSignal(false);

  async function load() {
    if (!subject) return;
    setFailed(false);
    try {
      const result = await auth.getPlatformProfile(subject.id);
      if (result.success) setProfile(result.data);
      else if (result.code === 404) setProfile({ profile: {} });
      else setFailed(true);
    } catch {
      setFailed(true);
    }
  }

  onSettled(() => void load());

  return (
    <>
      <Popover
        ariaLabel="Account"
        align="end"
        width={240}
        class="p-2 font-body text-sm"
        trigger={(trigger) => (
          <button
            {...trigger}
            aria-label="Account menu"
            class="grid size-9 shrink-0 place-items-center rounded-full transition-colors hover:bg-foreground/10 aria-expanded:bg-foreground/10 focus-visible:ring-2 focus-visible:ring-accent"
          >
            <Avatar
              name={profileDisplayLabel(profile()) || email}
              src={profile()?.pfp_url || undefined}
              shape="pill"
              class="size-8 overflow-hidden rounded-full border-border bg-accent/15 text-accent"
            />
          </button>
        )}
      >
        {(close) => (
          <>
            <div class="mx-2 mb-1 border-b border-border px-1 py-2">
              <Show when={profileDisplayLabel(profile())}>
                <p class="truncate font-semibold">
                  {profileDisplayLabel(profile())}
                </p>
              </Show>
              <p class="truncate text-muted-foreground">{email}</p>
            </div>
            <Show when={subject}>
              <Button
                variant="ghost"
                class="w-full justify-start"
                onClick={() => {
                  close();
                  setEditing(true);
                  if (!profile()) void load();
                }}
              >
                <User class="size-4" />
                Edit profile
              </Button>
            </Show>
            <Button
              variant="ghost"
              class="w-full justify-start"
              disabled={pending()}
              onClick={logout}
            >
              <LogOut class="size-4" />
              Sign out
            </Button>
          </>
        )}
      </Popover>
      <Show when={editing() && subject} keyed>
        {(actor) => (
          <Show
            when={profile()}
            keyed
            fallback={
              <Dialog
                open
                title="Edit profile"
                onOpenChange={(open) => setEditing(open)}
              >
                <Show
                  when={failed()}
                  fallback={<p role="status">Loading profile…</p>}
                >
                  <p role="alert" class="mb-3">
                    Could not load your profile.
                  </p>
                  <Button onClick={load}>Try again</Button>
                </Show>
              </Dialog>
            }
          >
            {(data) => (
              <ProfileEditorDialog
                data={data}
                actorId={actor.id}
                close={() => setEditing(false)}
                saved={setProfile}
              />
            )}
          </Show>
        )}
      </Show>
    </>
  );
}
