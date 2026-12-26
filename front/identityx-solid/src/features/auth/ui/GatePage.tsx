import { AuthLayout, Heading } from "@trieoh/identityx-sdk-ts-solid";
import type { ParentProps } from "solid-js";
import { Mark } from "@/features/home/Brand";
import { AuthBackground } from "./Background";

/** The sign-in page's look, for the account screens that take the place of the app. */
export function GatePage(
  props: ParentProps<{ title: string; description: string }>,
) {
  return (
    <AuthLayout align="top" background={<AuthBackground />}>
      <div class="z-10 flex w-full max-w-md flex-col">
        <Mark class="mx-auto mb-6 h-9 w-auto" />
        <Heading
          compact={false}
          title={props.title}
          subtitle={props.description}
        />
        {props.children}
      </div>
    </AuthLayout>
  );
}
