import { cn } from "@trieoh/ui-solid";
import Plus from "~icons/lucide/plus";

/** The first row of a list, which creates one more of what is in it. */
export const CreateRow = (props: {
  label: string;
  onClick: () => void;
  class?: string;
}) => (
  <button
    type="button"
    onClick={() => props.onClick()}
    class={cn(
      "group flex min-h-11 w-full shrink-0 cursor-pointer items-center gap-2.5 px-4 text-left text-sm font-medium text-ink transition-colors hover:bg-accent/5 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
      props.class,
    )}
  >
    <span class="grid size-7 shrink-0 place-items-center rounded-lg bg-accent/10 transition-colors group-hover:bg-accent/15">
      <Plus aria-hidden="true" class="size-4" />
    </span>
    {props.label}
  </button>
);
