import { cn, StatusPage, type StatusPageProps } from "@trieoh/ui-solid";

/** Takes the place of a page that can't be shown, with the links that lead out. */
export const PageStatus = (props: StatusPageProps) => (
  <StatusPage
    {...props}
    class={cn(
      "[&>span]:size-11 [&>span]:rounded-md [&>span]:border [&>span]:border-accent/20 [&>p]:text-balance [&>span]:text-ink",
      props.class,
    )}
  />
);
