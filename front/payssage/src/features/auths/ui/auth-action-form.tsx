import { Link } from "@tanstack/react-router";
import type { FormEvent, ReactNode } from "react";
import { CenteredPage } from "#/shared/ui/centered-page";
import { Button, buttonVariants } from "#/shared/ui/shadcn/button";

/** A page that sends one auth request, like asking for a new password. */
export function AuthActionForm({
  title,
  description,
  action,
  disabled,
  message,
  onSubmit,
  children,
}: {
  title: string;
  description: string;
  /** What the button says. */
  action: string;
  disabled: boolean;
  /** How the last request went. */
  message: string;
  onSubmit: (data: FormData) => void;
  children?: ReactNode;
}) {
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onSubmit(new FormData(event.currentTarget));
  }

  return (
    <CenteredPage title={title} description={description}>
      <form className="space-y-4" onSubmit={submit}>
        {children}
        <Button type="submit" className="w-full" disabled={disabled}>
          {action}
        </Button>
      </form>
      <p
        role="status"
        className="text-center text-sm text-muted-foreground empty:hidden"
      >
        {message}
      </p>
      <Link to="/auth" className={buttonVariants({ variant: "link" })}>
        Back to sign in
      </Link>
    </CenteredPage>
  );
}
