import { checkHandle, handleHelp } from "./Settings";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import {
  Avatar,
  Button,
  Dialog,
  InputLabel,
  Switch,
  toast,
} from "@trieoh/ui-solid";
import {
  Show,
  createSignal,
  createUniqueId,
  onCleanup,
  untrack,
} from "solid-js";
import Camera from "~icons/lucide/camera";
import Trash from "~icons/lucide/trash-2";
import { profileText } from "@/features/profiles/api/fields";
import {
  ImageRejected,
  uploadImage,
} from "@/features/storage/api/upload-image";
import { createSquareWebpThumbnail } from "@/features/storage/lib/thumbnail";
import type { AccountProfile } from "@/features/account/api/profile";

export function profileDisplayLabel(data?: AccountProfile) {
  if (data?.handle) return "@" + data.handle;
  return profileText(data?.profile.display_name);
}

export function ProfileEditorDialog(props: {
  data: AccountProfile;
  actorId: string;
  close: () => void;
  saved: (data: AccountProfile) => void;
}) {
  const { auth } = useAuth();
  const formId = createUniqueId();
  const [name, setName] = createSignal(
    untrack(() => String(props.data.profile.display_name ?? "")),
  );
  const [handle, setHandle] = createSignal(
    untrack(() => props.data.handle ?? ""),
  );
  const [visible, setVisible] = createSignal(
    untrack(() => props.data.visibility === "public"),
  );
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
  const busy = () => processing() || saving();
  const [dragging, setDragging] = createSignal(false);
  let input!: HTMLInputElement;

  async function choose(file?: File) {
    if (!file || busy()) return;
    if (
      !["image/jpeg", "image/png", "image/webp"].includes(file.type) ||
      file.size > 5 * 1024 * 1024
    ) {
      toast.error("Choose a PNG, JPEG or WebP file up to 5 MB.");
      return;
    }
    setProcessing(true);
    try {
      const image = await createSquareWebpThumbnail(file);
      if (disposed) return;
      clearPreview();
      pendingPhoto = image;
      preview = URL.createObjectURL(image);
      setPhoto(preview);
    } catch {
      toast.error("Could not read this image. Try another photo.");
    } finally {
      setProcessing(false);
    }
  }

  async function save() {
    if (busy()) return;
    setSaving(true);
    const profile = { ...props.data.profile };
    if (name().trim()) profile.display_name = name().trim();
    else delete profile.display_name;
    try {
      if (
        handle() &&
        handle() !== props.data.handle &&
        !(await checkHandle(handle()))
      )
        return;
      let current = photo();
      if (pendingPhoto || current?.startsWith("data:")) {
        try {
          let image = pendingPhoto;
          if (!image && current?.startsWith("data:image/")) {
            const legacy = await fetch(current);
            image = await createSquareWebpThumbnail(await legacy.blob());
          }
          if (!image) throw new Error("Invalid profile photo");
          current = await uploadImage(image);
          setPhoto(current);
          clearPreview();
        } catch (error) {
          toast.error(
            error instanceof ImageRejected
              ? "Photo not approved. Choose another image."
              : "Could not upload your photo. Please try again.",
          );
          return;
        }
      }
      const result = await auth.upsertPlatformProfile(props.actorId, {
        profile,
        handle: handle() || null,
        visibility: visible() ? "public" : "private",
        pfp_url: current,
      });
      if (!result.success) {
        toast.error(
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
      toast.error("Could not save your profile. Please try again.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog
      open
      title="Edit profile"
      description="Manage your handle, photo and profile visibility."
      class="font-body sm:max-w-115"
      preventClose={saving()}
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
        <div class="space-y-1.5">
          <InputLabel
            variant="filled"
            shape="soft"
            inputClass="border-border focus:border-accent/70"
            label="Handle"
            name="handle"
            value={handle()}
            onInput={(e) => setHandle(e.currentTarget.value)}
            disabled={saving()}
          />
          <p class="px-0.5 text-xs text-muted-foreground">{handleHelp}</p>
        </div>
        <div class="flex items-center justify-between gap-3 rounded-lg border border-border bg-background/40 px-3.5 py-2.5">
          <div class="space-y-0.5">
            <p class="text-xs font-medium text-foreground">Public profile</p>
            <p class="text-xs text-muted-foreground">
              Allow anyone with your link to view your profile.
            </p>
          </div>
          <Switch
            aria-label="Public profile"
            checked={visible()}
            disabled={saving()}
            onChange={setVisible}
          />
        </div>
      </form>
    </Dialog>
  );
}
