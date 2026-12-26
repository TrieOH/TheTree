import { Link } from "@tanstack/react-router";
import {
  type AccountGateState,
  legalLabel,
  legalUrl,
} from "@trieoh/front-core-react";
import { type FormEvent, useId } from "react";
import { CenteredPage } from "#/shared/ui/centered-page";
import { FormError } from "#/shared/ui/form/form-error";
import { FormField } from "#/shared/ui/form/form-field";
import { Button } from "#/shared/ui/shadcn/button";
import { Checkbox } from "#/shared/ui/shadcn/checkbox";
import { Label } from "#/shared/ui/shadcn/label";
import { textLinkClass } from "#/shared/ui/text-link";
import { GateFooter } from "./gate-footer";

/** Replaces the app while the account has no password. */
export function SetPassword({ gate }: { gate: AccountGateState }) {
  const id = useId();

  function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    void gate.savePassword(String(data.get("password")));
  }

  return (
    <CenteredPage
      title="Set your password"
      description="Choose a password so you can also sign in with your email."
    >
      <form key={gate.attempt} className="space-y-4" onSubmit={save}>
        <FormField
          label="New password"
          hint="At least 8 characters."
          type="password"
          name="password"
          autoComplete="new-password"
          minLength={8}
          required
        />
        {gate.pending.map((status) => (
          <div key={status.kind} className="flex items-center gap-2.5">
            <Checkbox id={`${id}-${status.kind}`} required />
            <Label
              htmlFor={`${id}-${status.kind}`}
              className="block cursor-pointer font-normal leading-normal"
            >
              I have read and accept the{" "}
              <Link
                to={legalUrl(status.kind)}
                target="_blank"
                className={textLinkClass}
              >
                {legalLabel(status.kind)}
              </Link>{" "}
              <span className="tabular-nums">v{status.current_version}</span>
            </Label>
          </div>
        ))}
        <Button
          type="submit"
          className="w-full"
          disabled={gate.busy || !gate.documentsLoaded}
        >
          Save password
        </Button>
      </form>
      <FormError className="text-center">{gate.error}</FormError>
      <GateFooter gate={gate} />
    </CenteredPage>
  );
}
