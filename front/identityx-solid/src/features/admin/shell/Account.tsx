import { useNavigate } from "@tanstack/solid-router";
import { useAuth, type ProfileData } from "@trieoh/identityx-sdk-ts-solid";
import {
  Avatar,
  Button,
  Dialog,
  FormError,
  InputLabel,
  Popover,
  toast,
} from "@trieoh/ui-solid";
import {
  Show,
  createSignal,
  createUniqueId,
  onSettled,
  untrack,
} from "solid-js";
import LogOut from "~icons/lucide/log-out";
import User from "~icons/lucide/user-round-pen";
import Camera from "~icons/lucide/camera";

type Profile = {
  profile: ProfileData;
  handle?: string | null;
  pfp_url?: string | null;
};
function displayName(data?: Profile) {
  const name = data?.profile.display_name;
  return typeof name === "string" ? name : "";
}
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
      await navigate({ to: "/", replace: true });
    } catch {
      toast.error("Could not sign out. Please try again.");
      setPending(false);
    }
  }
  const [editing, setEditing] = createSignal(false);
  const [profile, setProfile] = createSignal<Profile>();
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
          <button {...trigger} aria-label="Account menu" class="rounded-full">
            <Avatar
              name={displayName(profile()) || email}
              src={profile()?.pfp_url || undefined}
              class="size-8 rounded-full border-0 bg-accent/15 text-accent"
            />
          </button>
        )}
      >
        {(close) => (
          <>
            <div class="mx-2 mb-1 border-b border-border px-1 py-2">
              <Show when={displayName(profile())}>
                <p class="truncate font-semibold">{displayName(profile())}</p>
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
              <ProfileEditor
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

async function thumbnail(file: File) {
  const bitmap = await createImageBitmap(file);
  try {
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 256;
    const ctx = canvas.getContext("2d");
    if (!ctx) throw new Error();
    const side = Math.min(bitmap.width, bitmap.height);
    ctx.drawImage(
      bitmap,
      (bitmap.width - side) / 2,
      (bitmap.height - side) / 2,
      side,
      side,
      0,
      0,
      256,
      256,
    );
    return canvas.toDataURL("image/webp", 0.84);
  } finally {
    bitmap.close();
  }
}

function ProfileEditor(props: {
  data: Profile;
  actorId: string;
  close: () => void;
  saved: (data: Profile) => void;
}) {
  const { auth } = useAuth();
  const formId = createUniqueId();
  const [name, setName] = createSignal(untrack(() => displayName(props.data)));
  const [photo, setPhoto] = createSignal(untrack(() => props.data.pfp_url));
  const [processing, setProcessing] = createSignal(false);
  const [saving, setSaving] = createSignal(false);
  const [error, setError] = createSignal("");
  const busy = () => processing() || saving();
  let input!: HTMLInputElement;
  async function choose(file?: File) {
    if (!file || busy()) return;
    setError("");
    if (
      !["image/jpeg", "image/png", "image/webp"].includes(file.type) ||
      file.size > 5 * 1024 * 1024
    ) {
      setError("Choose a PNG, JPEG or WebP file up to 5 MB.");
      return;
    }
    setProcessing(true);
    try {
      setPhoto(await thumbnail(file));
    } catch {
      setError("Could not read this image. Try another photo.");
    } finally {
      setProcessing(false);
    }
  }
  async function save() {
    if (busy()) return;
    setSaving(true);
    setError("");
    const profile = { ...props.data.profile };
    if (name().trim()) profile.display_name = name().trim();
    else delete profile.display_name;
    try {
      const result = await auth.upsertPlatformProfile(props.actorId, {
        profile,
        handle: props.data.handle,
        pfp_url: photo(),
      });
      if (!result.success) {
        setError(
          result.code === 400
            ? "Check your profile details and try again."
            : "Could not save your profile. Please try again.",
        );
        return;
      }
      props.saved(result.data);
      props.close();
      toast.success("Profile saved.");
    } catch {
      setError("Could not save your profile. Please try again.");
    } finally {
      setSaving(false);
    }
  }
  return (
    <Dialog
      open
      title="Edit profile"
      description="Your display name and photo are public on IdentityX."
      class="font-body sm:max-w-115"
      preventClose={saving()}
      closable={!saving()}
      onOpenChange={(open) => {
        if (!open && !saving()) props.close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={saving()} onClick={props.close}>
            Cancel
          </Button>
          <Button type="submit" form={formId} disabled={busy()}>
            {saving() ? "Saving…" : "Save changes"}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        class="space-y-5 text-sm"
        onSubmit={(e) => {
          e.preventDefault();
          void save();
        }}
      >
        <div class="flex flex-wrap items-center gap-4">
          <Avatar
            name={name() || props.data.handle || "Profile"}
            src={photo() || undefined}
            class="size-20 rounded-full border-accent/20 bg-accent/10 text-xl text-accent"
          />
          <div class="min-w-0 flex-1 basis-40">
            <input
              hidden
              type="file"
              ref={(el) => {
                input = el;
              }}
              accept="image/png,image/jpeg,image/webp"
              aria-label="Profile photo"
              onChange={(e) => {
                void choose(e.currentTarget.files?.[0]);
                e.currentTarget.value = "";
              }}
            />
            <div class="flex flex-wrap items-center gap-1">
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={busy()}
                onClick={() => input.click()}
              >
                <Camera class="size-4" />
                {processing()
                  ? "Preparing…"
                  : photo()
                    ? "Change photo"
                    : "Add photo"}
              </Button>
              <Show when={photo()}>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  disabled={busy()}
                  onClick={() => {
                    setPhoto("");
                    setError("");
                  }}
                >
                  Remove
                </Button>
              </Show>
            </div>
            <p class="mt-2 text-xs text-muted-foreground">
              PNG, JPEG or WebP · 5 MB max
            </p>
          </div>
        </div>
        <InputLabel
          variant="filled"
          shape="soft"
          inputClass="border-border focus:border-accent/70"
          name="display_name"
          label="Display name"
          autocomplete="nickname"
          disabled={saving()}
          value={name()}
          onInput={(e) => setName(e.currentTarget.value)}
        />
        <FormError>{error()}</FormError>
      </form>
    </Dialog>
  );
}
