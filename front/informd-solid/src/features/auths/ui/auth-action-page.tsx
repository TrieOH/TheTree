import type { JSX } from "@solidjs/web";
import { Link } from "@tanstack/solid-router";
import {
  AuthLayout,
  AuthUIProvider,
} from "@trieoh/identityx-sdk-ts-solid";
import { buttonVariants, Callout, toast } from "@trieoh/ui-solid";
import { Show } from "solid-js";

export function authActionFailed(message: string) {
  toast.error(message);
  return Promise.resolve();
}

/** The page behind a link sent by email, which only works with its token. */
export function AuthActionPage(props: {
  token?: string;
  children: (token: string) => JSX.Element;
}) {
  return (
    <AuthUIProvider locale="en">
      <AuthLayout>
        <div class="w-full max-w-md space-y-6 text-center">
          <Show
            when={props.token}
            keyed
            fallback={
              <Callout tone="destructive" class="text-left">
                This link is incomplete. Open it again from the email.
              </Callout>
            }
          >
            {(token) => props.children(token)}
          </Show>
          <Link to="/" class={buttonVariants({ variant: "link" })}>
            Back to sign in
          </Link>
        </div>
      </AuthLayout>
    </AuthUIProvider>
  );
}
