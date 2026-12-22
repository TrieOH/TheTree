import type { JSX } from "@solidjs/web";
import { EmptyState } from "@trieoh/ui-solid";

/** Standard empty state for lists, tables, and directories in the admin. */
export function AdminEmptyState(props: {
  icon?: JSX.Element;
  title: JSX.Element;
  description?: JSX.Element;
  action?: JSX.Element;
}) {
  return (
    <div role="status">
      <EmptyState
        class="rounded-xl border-border px-6 py-12 shadow-none [&_h3]:font-heading [&_h3]:text-sm [&_p]:text-xs"
        {...props}
      />
    </div>
  );
}
