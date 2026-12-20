import type { JSX } from "@solidjs/web";
import { Link, useLocation } from "@tanstack/solid-router";
import { Breadcrumb as UIBreadcrumb } from "@trieoh/ui-solid";
import { createMemo } from "solid-js";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Path-derived crumbs; ids and long segments are abbreviated. */
export function Breadcrumb(): JSX.Element {
  const location = useLocation();

  const crumbs = createMemo(() => {
    const segments = location().pathname.split("/").filter(Boolean);
    return segments.map((segment, index) => {
      const label = segment.charAt(0).toUpperCase() + segment.slice(1);
      return {
        path: `/${segments.slice(0, index + 1).join("/")}`,
        label:
          UUID.test(segment) || label.length > 20
            ? `${label.slice(0, 4)}...${label.slice(-2)}`
            : label,
      };
    });
  });

  return (
    <UIBreadcrumb
      ariaLabel="Breadcrumb"
      items={crumbs()}
      renderLink={(item, linkProps) => (
        <Link to={item().path} class={linkProps.class}>
          {item().label}
        </Link>
      )}
    />
  );
}
