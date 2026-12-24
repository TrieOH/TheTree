import type { JSX } from "@solidjs/web";
import { createContext, onCleanup, useContext } from "solid-js";

export interface LayoutContextValue {
  /** Replace the header slot content. Pass null to clear. */
  setHeader: (render: (() => JSX.Element) | null) => void;
}

export const LayoutContext = createContext<LayoutContextValue | null>(null);

/**
 * Call once in a child page of `/admin/$namespaceID` or `/admin/form/$formID`
 * to fill the layout's header slot (between the breadcrumb and the tabs). The
 * render function runs in the layout, so it stays reactive to the page's
 * signals; the slot clears when the page unmounts.
 *
 * @example
 * function FormsPage() {
 *   useLayoutHeader(() => (
 *     <div class="flex items-center justify-between">
 *       <h1 class="text-xl font-semibold">Forms</h1>
 *       <Button onClick={() => setOpen(true)}>New Form</Button>
 *     </div>
 *   ));
 *   return <FormsTable />;
 * }
 */
export function useLayoutHeader(render: () => JSX.Element) {
  const ctx = useContext(LayoutContext);
  if (!ctx) throw new Error("useLayoutHeader must be used inside Layout");
  ctx.setHeader(render);
  onCleanup(() => ctx.setHeader(null));
}
