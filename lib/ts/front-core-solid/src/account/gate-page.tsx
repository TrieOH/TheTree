import { AuthLayout, Heading } from "@trieoh/identityx-sdk-ts-solid";
import type { Component, ParentProps } from "solid-js";

export type GatePageProps = ParentProps<{
  title: string;
  description: string;
}>;

/** Frames a screen that takes the place of the app. */
export type GatePage = Component<GatePageProps>;

export function DefaultGatePage(props: GatePageProps) {
  return (
    <AuthLayout>
      <div class="z-10 flex w-full max-w-md flex-col">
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
