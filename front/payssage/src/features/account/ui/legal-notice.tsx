import { Link } from "@tanstack/react-router";
import {
  type AccountGateState,
  legalLabel,
  legalUrl,
} from "@trieoh/front-core-react";
import { FormError } from "#/shared/ui/form/form-error";
import { Button } from "#/shared/ui/shadcn/button";
import { textLinkClass } from "#/shared/ui/text-link";

/** Asks for the acceptance above the app, while the deadline hasn't passed. */
export function LegalNotice({ gate }: { gate: AccountGateState }) {
  return (
    <section
      aria-label="Account requirements"
      className="border-b border-border bg-accent/10 px-4 py-3 text-sm sm:px-7"
    >
      <div className="mx-auto flex max-w-6xl flex-col gap-3 md:flex-row md:items-center md:justify-between md:gap-6">
        <p>
          <span className="font-medium">
            A new version of the legal documents requires your acceptance.
          </span>{" "}
          {gate.deadline && (
            <span className="text-muted-foreground">
              Deadline:{" "}
              <time dateTime={gate.deadline} className="whitespace-nowrap">
                {new Date(gate.deadline).toLocaleDateString("en", {
                  dateStyle: "long",
                })}
              </time>
              .
            </span>
          )}
        </p>
        <ul className="flex shrink-0 flex-col gap-2 sm:flex-row sm:flex-wrap sm:gap-x-5">
          {gate.pending.map((status) => (
            <li
              key={status.kind}
              className="flex items-center justify-between gap-2.5"
            >
              <Link
                to={legalUrl(status.kind)}
                target="_blank"
                className={textLinkClass}
              >
                {legalLabel(status.kind)}
              </Link>
              <Button
                variant="outline"
                size="sm"
                aria-label={`Accept ${legalLabel(status.kind)}`}
                disabled={gate.busy}
                onClick={() => gate.accept(status)}
              >
                Accept
              </Button>
            </li>
          ))}
        </ul>
      </div>
      <FormError className="mx-auto mt-2 max-w-6xl">{gate.error}</FormError>
    </section>
  );
}
