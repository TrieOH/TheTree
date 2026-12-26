import type { JSX } from "@solidjs/web";
import { cn } from "./lib/cn";

export interface LinkProps {
  href: string;
  /** Opens `href` in a new tab. */
  external?: boolean;
  children: JSX.Element;
  class?: string;
  title?: string;
  "aria-label"?: string;
}

/** For other sites, email addresses and screens outside the router. App routes use the router's `Link`. */
export function Link(props: LinkProps) {
  return (
    <a
      href={props.href}
      target={props.external ? "_blank" : undefined}
      rel={props.external ? "noopener noreferrer" : undefined}
      title={props.title}
      aria-label={props["aria-label"]}
      class={cn(
        "text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
        props.class,
      )}
    >
      {props.children}
    </a>
  );
}
