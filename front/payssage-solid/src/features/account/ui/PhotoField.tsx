import { Avatar, Button } from "@trieoh/ui-solid";
import {
  ALLOWED_IMAGE_TYPES,
  validateImageFileSync,
} from "@trieoh/front-core/storage/profile-upload";
import { createMemo, createSignal, onCleanup, Show } from "solid-js";
import Camera from "~icons/lucide/camera";
import Trash from "~icons/lucide/trash-2";
import Undo from "~icons/lucide/undo-2";

/** A new photo, `null` to take away the one there is, or nothing to keep it. */
export type PhotoChange = File | null | undefined;

/** The person's photo, to click or to drop another one on. */
export function PhotoField(props: {
  /** Shown as initials while there is no photo. */
  name: string;
  /** The one saved now. */
  saved?: string;
  value: PhotoChange;
  disabled: boolean;
  onChange: (photo: PhotoChange) => void;
  onReject: (reason: string) => void;
}) {
  let input!: HTMLInputElement;
  const [dragging, setDragging] = createSignal(false);
  const preview = createMemo(() => {
    if (!props.value) return undefined;
    const url = URL.createObjectURL(props.value);
    onCleanup(() => URL.revokeObjectURL(url));
    return url;
  });
  const shown = () =>
    props.value === null ? undefined : (preview() ?? props.saved);
  function choose(file?: File) {
    if (!file || props.disabled) return;
    const checked = validateImageFileSync(file);
    if (checked.ok) props.onChange(file);
    else props.onReject(checked.error);
  }
  return (
    <div
      class="relative"
      onDragOver={(event) => {
        event.preventDefault();
        setDragging(true);
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={(event) => {
        event.preventDefault();
        setDragging(false);
        choose(event.dataTransfer?.files[0]);
      }}
    >
      <input
        ref={(element) => {
          input = element;
        }}
        hidden
        type="file"
        accept={ALLOWED_IMAGE_TYPES.join(",")}
        onChange={(event) => {
          choose(event.currentTarget.files?.[0]);
          // The same file can be chosen again after it is taken away.
          event.currentTarget.value = "";
        }}
      />
      <button
        type="button"
        disabled={props.disabled}
        data-dragging={dragging() ? "" : undefined}
        class="flex w-full cursor-pointer items-center gap-4 rounded-lg border border-dashed border-input bg-muted/40 p-4 text-left transition-colors outline-none hover:border-accent/60 hover:bg-accent/5 focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-60 data-dragging:border-accent data-dragging:bg-accent/10"
        onClick={() => input.click()}
      >
        <span class="pointer-events-none relative shrink-0">
          <Avatar
            name={props.name}
            src={shown()}
            class="size-16 rounded-full border-accent/20 bg-accent/12 font-heading text-xl text-ink"
          />
          <span class="absolute -right-1 -bottom-1 grid size-7 place-items-center rounded-full border-2 border-card bg-accent text-accent-foreground">
            <Camera class="size-3.5" aria-hidden="true" />
          </span>
        </span>
        <span class="pointer-events-none grid min-w-0 gap-1">
          <span class="font-medium">
            {dragging()
              ? "Solte a foto aqui"
              : shown()
                ? "Trocar foto"
                : "Escolher foto"}
          </span>
          <span class="text-xs leading-relaxed text-muted-foreground">
            <span class="block pointer-coarse:hidden">
              Clique ou solte uma imagem aqui.
            </span>
            PNG, JPG ou WebP de até 10 MB
          </span>
        </span>
      </button>
      <Show when={shown() || props.value === null}>
        <Button
          size="sm"
          variant="ghost"
          class="absolute top-2 right-2 text-muted-foreground"
          disabled={props.disabled}
          onClick={() =>
            props.onChange(shown() && props.saved ? null : undefined)
          }
        >
          {shown() ? (
            <Trash class="size-3.5" aria-hidden="true" />
          ) : (
            <Undo class="size-3.5" aria-hidden="true" />
          )}
          {shown() ? "Remover" : "Desfazer"}
        </Button>
      </Show>
    </div>
  );
}
