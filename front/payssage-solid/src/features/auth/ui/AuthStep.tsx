import type { JSX } from "@solidjs/web";
import { Link } from "@tanstack/solid-router";
import { toast } from "@trieoh/ui-solid";
import { Show, type ParentProps } from "solid-js";

/** One step of getting into the account, laid out like the sign-in. */
export function AuthStep(
  props: ParentProps<{
    /** Only for how it ended: what went wrong, unless `done`. */
    icon?: JSX.Element;
    done?: boolean;
    title: string;
    description: string;
  }>,
) {
  return (
    <div class="mx-auto max-w-96">
      <header
        role={props.icon ? (props.done ? "status" : "alert") : undefined}
        class="mb-5 text-center text-balance"
      >
        <Show when={props.icon}>
          <span
            aria-hidden="true"
            class="mx-auto mb-4 grid size-11 place-items-center rounded-md border border-accent/20 bg-accent/10 text-ink [&>svg]:size-5"
          >
            {props.icon}
          </span>
        </Show>
        <h1 class="font-heading text-2xl font-semibold tracking-tight">
          {props.title}
        </h1>
        <p class="mt-1.5 text-sm text-muted-foreground">{props.description}</p>
      </header>
      {props.children}
    </div>
  );
}

export const BackToSignIn = () => (
  <Link
    to="/auth"
    class="mx-auto mt-5 block w-fit text-sm font-medium text-muted-foreground transition-colors hover:text-foreground"
  >
    Voltar para o login
  </Link>
);

export const authFailed = async (message: string) => {
  toast.error(message);
};
