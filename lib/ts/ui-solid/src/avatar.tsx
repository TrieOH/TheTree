import { Show, createEffect, createSignal } from "solid-js";
import { cn } from "./lib/cn";
import { shapeClass, type Shape } from "./lib/shape";

export interface AvatarProps {
  name: string;
  src?: string;
  initials?: string;
  size?: "sm" | "md" | "lg";
  shape?: Shape;
  class?: string;
}
const sizes = {
  sm: "size-7 text-[10px]",
  md: "size-9 text-xs",
  lg: "size-12 text-sm",
};
/**
 * A person's or thing's picture, or its initials. The initials stay until the
 * picture is there to take their place, so the circle is never left empty.
 */
export function Avatar(props: AvatarProps) {
  const [failedSource, setFailedSource] = createSignal<string>();
  const source = () =>
    props.src && props.src !== failedSource() ? props.src : undefined;
  const [shown, setShown] = createSignal<{ src: string; late: boolean }>();
  /** The picture took a while: it fades in over the initials. */
  const late = () => shown()?.src === source() && shown()?.late;
  const loaded = () => shown() !== undefined && shown()?.src === source();
  let image: HTMLImageElement | undefined;

  // One already downloaded is drawn with the page, with no fade.
  createEffect(source, (src) => {
    if (src && image?.complete && image.naturalWidth > 0)
      setShown({ src, late: false });
  });

  const initials = () => {
    if (props.initials) return props.initials;
    const words = props.name.trim().split(/\s+/).filter(Boolean);
    if (!words.length) return "?";
    return (
      words.length === 1
        ? words[0].slice(0, 2)
        : words[0][0] + words[words.length - 1][0]
    ).toLocaleUpperCase();
  };
  return (
    <span
      role="img"
      aria-label={props.name}
      class={cn(
        "relative inline-flex shrink-0 items-center justify-center overflow-hidden rounded-md border border-border bg-muted font-semibold text-foreground",
        sizes[props.size ?? "md"],
        shapeClass(props.shape),
        props.class,
      )}
    >
      <Show when={!loaded() || late()}>
        <span
          class={cn("transition-opacity duration-150", loaded() && "opacity-0")}
        >
          {initials()}
        </span>
      </Show>
      <Show when={source()}>
        {(src) => (
          <img
            ref={(element) => {
              image = element;
            }}
            src={src()}
            alt=""
            onLoad={() => {
              if (!loaded()) setShown({ src: src(), late: true });
            }}
            onError={() => {
              setFailedSource(src());
            }}
            class={cn(
              "absolute inset-0 size-full object-cover",
              !loaded() && "opacity-0",
              late() && "transition-opacity duration-150",
            )}
          />
        )}
      </Show>
    </span>
  );
}
