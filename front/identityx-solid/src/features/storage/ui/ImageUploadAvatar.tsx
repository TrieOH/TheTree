import { Avatar, Button, cn, toast } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Camera from "~icons/lucide/camera";
import Loader2 from "~icons/lucide/loader-2";
import Trash2 from "~icons/lucide/trash-2";
import { ImageRejected, uploadImage } from "../api/upload-image";
import { createSquareWebpThumbnail } from "../lib/thumbnail";

export function ImageUploadAvatar(props: {
  name: string;
  src?: string | null;
  label: string;
  hint?: string;
  field?: string;
  disabled?: boolean;
  onUploadingChange?: (uploading: boolean) => void;
  onChange: (nextUrl: string) => void;
}) {
  const [uploading, setUploading] = createSignal(false);
  let inputRef: HTMLInputElement | undefined;

  async function handleFile(file?: File) {
    if (!file || uploading()) return;
    setUploading(true);
    props.onUploadingChange?.(true);
    try {
      const processed = await createSquareWebpThumbnail(file);
      const url = await uploadImage(processed, props.field ?? "pfpUrl");
      props.onChange(url);
      toast.success("Image uploaded.");
    } catch (err) {
      if (err instanceof ImageRejected) {
        toast.error("This image was rejected by moderation.");
      } else {
        toast.error("Could not upload image. Please try again.");
      }
    } finally {
      setUploading(false);
      props.onUploadingChange?.(false);
      if (inputRef) inputRef.value = "";
    }
  }

  return (
    <div class="flex items-center gap-4">
      <input
        ref={(el) => {
          inputRef = el;
        }}
        type="file"
        accept="image/png,image/jpeg,image/webp"
        class="hidden"
        disabled={props.disabled || uploading()}
        onChange={(e) => void handleFile(e.currentTarget.files?.[0])}
      />
      <button
        type="button"
        disabled={props.disabled || uploading()}
        aria-label={`Upload ${props.label.toLowerCase()}`}
        onClick={() => inputRef?.click()}
        class={cn(
          "group relative size-14 shrink-0 overflow-hidden rounded-full border border-border transition-opacity focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent",
          (props.disabled || uploading()) && "cursor-not-allowed opacity-60",
        )}
      >
        <Avatar
          size="lg"
          shape="pill"
          name={props.name}
          src={props.src || undefined}
          class="size-full border-none bg-accent/15 text-accent"
        />
        <span
          class={cn(
            "absolute inset-0 flex items-center justify-center bg-black/50 text-white transition-opacity",
            uploading() ? "opacity-100" : "opacity-0 group-hover:opacity-100",
          )}
        >
          {uploading() ? (
            <Loader2 class="size-4 animate-spin" aria-hidden="true" />
          ) : (
            <Camera class="size-4" aria-hidden="true" />
          )}
        </span>
      </button>

      <div class="min-w-0 flex-1 space-y-1">
        <p class="text-xs font-medium text-foreground">{props.label}</p>
        <p class="text-xs text-muted-foreground">
          {props.hint ?? "Click the image to upload PNG, JPG or WebP."}
        </p>
        <Show when={props.src}>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={props.disabled || uploading()}
            class="h-6 px-1.5 text-xs text-destructive hover:text-destructive"
            onClick={() => props.onChange("")}
          >
            <Trash2 class="size-3" aria-hidden="true" />
            Remove
          </Button>
        </Show>
      </div>
    </div>
  );
}
