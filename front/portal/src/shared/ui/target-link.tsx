import type { JSX } from "@solidjs/web";
import { Link } from "@tanstack/solid-router";

/** A link to a page of the portal, or to another site in a new tab. */
export function TargetLink(props: {
  target: { to: string; search?: Record<string, string>; hash?: string } | { href: string };
  class?: string;
  onClick?: () => void;
  /** Marks the one Enter opens. */
  open?: boolean;
  children: JSX.Element;
}) {
  const inside = () => ("to" in props.target ? props.target : null);
  return (
    <>
      {inside() ? (
        <Link
          to={inside()!.to as never}
          search={(inside()!.search ?? {}) as never}
          hash={inside()!.hash}
          onClick={() => props.onClick?.()}
          data-open={props.open ? "" : undefined}
          class={props.class}
        >
          {props.children}
        </Link>
      ) : (
        <a
          href={(props.target as { href: string }).href}
          target="_blank"
          rel="noopener"
          onClick={() => props.onClick?.()}
          data-open={props.open ? "" : undefined}
          class={props.class}
        >
          {props.children}
        </a>
      )}
    </>
  );
}
