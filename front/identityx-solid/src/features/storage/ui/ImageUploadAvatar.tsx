import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { Avatar, Button, cn, toast } from "@trieoh/ui-solid";
import { Effect } from "effect";
import { createSignal, onCleanup, Show } from "solid-js";
import Camera from "~icons/lucide/camera";
import Trash2 from "~icons/lucide/trash-2";
import { ImageRejected, uploadImageEffect } from "../api/upload-image";
import { avatarInputError, createSquareWebpThumbnail, isAvatarInputFile } from "../lib/thumbnail";

export type PendingImage = File | "" | undefined;

export function resolvePendingImage(
  pending: PendingImage,
  currentUrl?: string | null,
  field = "pfpUrl",
): Promise<string | undefined> {
  if (pending === undefined) return Promise.resolve(currentUrl || undefined);
  if (pending === "") return Promise.resolve("");

  return Effect.runPromise(
    Effect.gen(function* () {
      const processed = yield* Effect.tryPromise(() =>
        createSquareWebpThumbnail(pending),
      );
      return yield* uploadImageEffect(processed, field);
    }).pipe(
      Effect.tapError((err) =>
        Effect.sync(() => {
          toast.error(
            err instanceof ImageRejected
              ? "This image was rejected by moderation."
              : "Could not upload image. Please try again.",
          );
        }),
      ),
    ),
  );
}

export function ImageUploadAvatar(props: {
  name: string;
  src?: string | null;
  pending?: PendingImage;
  label: string;
  hint?: string;
  disabled?: boolean;
  onChange: (next: PendingImage) => void;
}) {
  const [previewUrl, setPreviewUrl] = createSignal<string>();
  let inputRef: HTMLInputElement | undefined;

  function revokePreview() {
    const prev = previewUrl();
    if (prev) URL.revokeObjectURL(prev);
    setPreviewUrl(undefined);
  }

  onCleanup(revokePreview);

  function handleFile(file?: File) {
    if (!file) return;
    if (inputRef) inputRef.value = "";
    if (!isAvatarInputFile(file)) {
      toast.error(avatarInputError);
      return;
    }
    revokePreview();
    setPreviewUrl(URL.createObjectURL(file));
    props.onChange(file);
  }

  function remove() {
    revokePreview();
    props.onChange("");
  }

  const displaySrc = () => {
    if (props.pending === "") return undefined;
    if (props.pending instanceof File) return previewUrl();
    return resolveStorageUrl(props.src) || undefined;
  };

  return (
    <div class="flex items-center gap-4">
      <input
        ref={(el) => {
          inputRef = el;
        }}
        type="file"
        accept="image/png,image/jpeg,image/webp"
        class="hidden"
        disabled={props.disabled}
        onChange={(e) => handleFile(e.currentTarget.files?.[0])}
      />
      <button
        type="button"
        disabled={props.disabled}
        aria-label={`Upload ${props.label.toLowerCase()}`}
        onClick={() => inputRef?.click()}
        class={cn(
          "group relative size-14 shrink-0 overflow-hidden rounded-full border border-border transition-opacity focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent",
          props.disabled && "cursor-not-allowed opacity-60",
        )}
      >
        <Avatar
          size="lg"
          shape="pill"
          name={props.name}
          src={displaySrc()}
          class="size-full border-none bg-accent/15 text-accent"
        />
        <span class="absolute inset-0 flex items-center justify-center bg-black/50 text-white opacity-0 transition-opacity group-hover:opacity-100">
          <Camera class="size-4" aria-hidden="true" />
        </span>
      </button>

      <div class="min-w-0 flex-1 space-y-1">
        <p class="text-xs font-medium text-foreground">{props.label}</p>
        <p class="text-[11px] text-muted-foreground">
          {props.pending instanceof File
            ? "Ready to upload when you save changes."
            : (props.hint ?? "Click the image to select PNG, JPG or WebP.")}
        </p>
        <Show when={displaySrc()}>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={props.disabled}
            class="px-2 text-xs text-destructive hover:text-destructive"
            onClick={remove}
          >
            <Trash2 class="size-3" aria-hidden="true" />
            Remove
          </Button>
        </Show>
      </div>
    </div>
  );
}
