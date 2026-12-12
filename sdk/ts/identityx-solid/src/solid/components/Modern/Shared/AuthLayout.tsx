import { dynamic, type JSX } from "@solidjs/web";
import type { ParentProps } from "solid-js";
import { useAuthUI } from "./ui";

export interface AuthLayoutProps extends ParentProps {
  /** Full pages own the main landmark. Use a div inside an existing main. */
  as?: "main" | "div";
  class?: string;
  backLink?: ParentProps["children"];
  /** Replaces the default blurred blobs. `false` removes the background. */
  background?: JSX.Element | false;
  /** `top` keeps the form anchored while its height changes; `center` centres it vertically. */
  align?: "center" | "top";
}
export function DefaultBackground() {
  return (
    <>
      <div class="absolute top-[-10%] left-[-10%] w-[40%] h-[40%] bg-primary/20 rounded-full blur-3xl pointer-events-none" />
      <div class="absolute bottom-[-10%] right-[-10%] w-[40%] h-[40%] bg-primary/20 rounded-full blur-3xl pointer-events-none" />
    </>
  );
}

export function AuthLayout(props: AuthLayoutProps) {
  const ui = useAuthUI();
  const Root = dynamic(() => props.as ?? (ui.compact ? "div" : "main"));
  return (
    <Root
      class={
        ui.compact
          ? `w-full text-foreground antialiased ${props.class ?? ""}`
          : `isolate bg-background h-full text-foreground min-h-screen relative overflow-hidden flex flex-col px-4 py-6 antialiased ${props.class ?? ""}`
      }
    >
      {props.background === undefined
        ? !ui.compact && <DefaultBackground />
        : props.background}
      {props.backLink && <div class="relative z-10 pt-4">{props.backLink}</div>}
      <div
        class={
          ui.compact
            ? "relative z-10 flex justify-center"
            : `relative z-10 flex-1 flex justify-center ${props.align === "top" ? "items-start pt-[12vh]" : "items-center"}`
        }
      >
        {props.children}
      </div>
    </Root>
  );
}
