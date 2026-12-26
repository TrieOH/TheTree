/**
 * Control heights, set in `tailwind.css` and taller on touch screens. Buttons,
 * inputs and selects of the same size share one, so they line up side by side.
 * The fallback covers apps that render the SDK screens without that file.
 */
export const controlHeight = {
  xs: "h-[var(--control-xs,1.75rem)]",
  sm: "h-[var(--control-sm,2rem)]",
  md: "h-[var(--control-md,2.25rem)]",
  lg: "h-[var(--control-lg,2.5rem)]",
};

/** The same heights as a square, for buttons with only an icon. */
export const controlSquare = {
  xs: "size-[var(--control-xs,1.75rem)]",
  sm: "size-[var(--control-sm,2rem)]",
  md: "size-[var(--control-md,2.25rem)]",
};
