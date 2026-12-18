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
  onCleanup,
  onSettled,
  untrack,
} from "solid-js";
import { PhotoRejected, uploadPhoto } from "@/features/profiles/api/photo";
import { profileKeys } from "@/features/profiles/api";
import { appQueryClient } from "@/shared/lib/query-client";
import LogOut from "~icons/lucide/log-out";
import User from "~icons/lucide/user-round-pen";
import Trash from "~icons/lucide/trash-2";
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
      appQueryClient.clear();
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
          <button
            {...trigger}
            aria-label="Account menu"
            class="grid size-9 shrink-0 place-items-center rounded-full transition-colors hover:bg-foreground/10 aria-expanded:bg-foreground/10 focus-visible:ring-2 focus-visible:ring-accent"
          >
            <Avatar
              name={displayName(profile()) || email}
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

async function thumbnail(file: Blob) {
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
    return new Promise<Blob>((resolve, reject) =>
      canvas.toBlob(
        (blob) =>
          blob ? resolve(blob) : reject(new Error("Image encoding failed")),
        "image/webp",
        0.84,
      ),
    );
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
  let preview: string | undefined;
  let pendingPhoto: Blob | undefined;
  let disposed = false;
  function clearPreview() {
    if (preview) URL.revokeObjectURL(preview);
    preview = undefined;
    pendingPhoto = undefined;
  }
  onCleanup(() => {
    disposed = true;
    clearPreview();
  });
  const [processing, setProcessing] = createSignal(false);
  const [saving, setSaving] = createSignal(false);
  const [error, setError] = createSignal("");
  const busy = () => processing() || saving();
  const [dragging, setDragging] = createSignal(false);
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
      const image = await thumbnail(file);
      if (disposed) return;
      clearPreview();
      pendingPhoto = image;
      preview = URL.createObjectURL(image);
      setPhoto(preview);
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
      let current = photo();
      if (pendingPhoto || current?.startsWith("data:")) {
        try {
          let image = pendingPhoto;
          if (!image && current?.startsWith("data:image/")) {
            const legacy = await fetch(current);
            image = await thumbnail(await legacy.blob());
          }
          if (!image) throw new Error("Invalid profile photo");
          current = await uploadPhoto(image);
          setPhoto(current);
          clearPreview();
        } catch (error) {
          setError(
            error instanceof PhotoRejected
              ? "Photo not approved. Choose another image."
              : "Could not upload your photo. Please try again.",
          );
          return;
        }
      }
      const result = await auth.upsertPlatformProfile(props.actorId, {
        profile,
        handle: props.data.handle,
        pfp_url: current,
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
      void appQueryClient.invalidateQueries({ queryKey: profileKeys.all });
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
        <div class="grid gap-2">
          <div class="flex items-center justify-between">
            <span class="font-medium">Profile photo</span>
            <Show when={photo()}>
              <button
                type="button"
                class="inline-flex items-center gap-1.5 rounded-md px-1 py-1 text-xs text-muted-foreground hover:text-destructive disabled:opacity-50"
                disabled={busy()}
                onClick={() => {
                  clearPreview();
                  setPhoto("");
                  setError("");
                }}
              >
                <Trash class="size-3.5" aria-hidden="true" />
                Remove
              </button>
            </Show>
          </div>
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
          <button
            type="button"
            aria-label={photo() ? "Change photo" : "Add photo"}
            class="group flex w-full items-center gap-4 rounded-lg border border-dashed border-input bg-background/50 p-4 text-left transition-colors hover:border-accent/60 hover:bg-accent/5 focus-visible:ring-2 focus-visible:ring-accent disabled:opacity-60 data-[dragging=true]:border-accent data-[dragging=true]:bg-accent/10"
            data-dragging={dragging()}
            disabled={busy()}
            onClick={() => input.click()}
            onDragOver={(event) => {
              event.preventDefault();
              setDragging(true);
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={(event) => {
              event.preventDefault();
              setDragging(false);
              void choose(event.dataTransfer?.files[0]);
            }}
          >
            <span class="pointer-events-none relative shrink-0">
              <Avatar
                name={name() || props.data.handle || "Profile"}
                src={photo() || undefined}
                shape="pill"
                class="size-16 border-border bg-accent/10 text-xl text-accent"
              />
              <span class="absolute -right-1 -bottom-1 grid size-7 place-items-center rounded-full border-2 border-card bg-accent text-accent-foreground">
                <Camera class="size-3.5" aria-hidden="true" />
              </span>
            </span>
            <span class="pointer-events-none grid min-w-0 gap-1">
              <span class="font-medium">
                {processing()
                  ? "Preparing…"
                  : dragging()
                    ? "Drop photo here"
                    : photo()
                      ? "Change photo"
                      : "Add photo"}
              </span>
              <span class="text-xs leading-relaxed text-muted-foreground">
                <span class="hidden sm:block">Click or drop an image here</span>
                PNG, JPEG or WebP · Up to 5 MB
              </span>
            </span>
          </button>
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
