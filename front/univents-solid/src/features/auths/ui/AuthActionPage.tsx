import type { JSX } from "@solidjs/web";
import { Show, type ParentProps } from "solid-js";
import Logo from "@/shared/ui/Logo";

export function AuthActionPage(
  props: ParentProps<{ title?: string; description?: string }>,
): JSX.Element {
  return (
    <main class="relative isolate grid min-h-svh place-items-center px-6 pb-28 pt-10">
      <div
        aria-hidden="true"
        class="pointer-events-none absolute inset-0 -z-10 bg-[radial-gradient(ellipse_24rem_19rem_at_50%_42%,color-mix(in_oklab,var(--primary)_7%,transparent),transparent)] sm:bg-[radial-gradient(ellipse_31rem_22rem_at_50%_42%,color-mix(in_oklab,var(--primary)_7%,transparent),transparent)]"
      />
      <div class="w-full max-w-sm">
        <div class="mb-8 w-28 sm:mb-10 sm:w-32">
          <Logo home variant="complete" priority imgClassName="h-auto" />
        </div>
        <Show when={props.title}>
          <header class="mb-6 space-y-2">
            <h1 class="text-xl font-semibold tracking-tight sm:text-2xl">{props.title}</h1>
            <p class="text-sm leading-relaxed text-muted-foreground">{props.description}</p>
          </header>
        </Show>
        {props.children}
      </div>
    </main>
  );
}
