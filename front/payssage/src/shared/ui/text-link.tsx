import type * as React from "react";
import { cn } from "#/shared/lib/utils";
import { buttonVariants } from "#/shared/ui/shadcn/button";

/** For the router's `Link`, when it is part of a text. */
export const textLinkClass = cn(
  buttonVariants({ variant: "link" }),
  "inline h-auto whitespace-normal rounded-sm p-0 text-foreground text-[length:inherit] underline",
);

/** A link to another site or to an email address. */
export function TextLink({ className, ...props }: React.ComponentProps<"a">) {
  return <a className={cn(textLinkClass, className)} {...props} />;
}
