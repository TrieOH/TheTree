import { Link } from "@tanstack/solid-router";
import { AuthLayout } from "@trieoh/identityx-sdk-ts-solid";
import { toast } from "@trieoh/ui-solid";
import type { ParentProps } from "solid-js";
import { AuthBackground } from "./Background";

export function authActionFailed(message: string) {
  toast.error(message);
  return Promise.resolve();
}

export function AuthActionShell(props: ParentProps) {
  return (
    <AuthLayout as="div" background={<AuthBackground />}>
      <div class="w-full max-w-md space-y-6">
        {props.children}
        <Link
          to="/auth"
          class="block text-center text-sm text-accent hover:underline"
        >
          Back to sign in
        </Link>
      </div>
    </AuthLayout>
  );
}
