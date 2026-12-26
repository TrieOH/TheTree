import { Link } from "@tanstack/react-router";
import {
  type AccountGateState,
  legalLabel,
  legalUrl,
} from "@trieoh/front-core-react";
import { CenteredPage } from "#/shared/ui/centered-page";
import { FormError } from "#/shared/ui/form/form-error";
import { Button } from "#/shared/ui/shadcn/button";
import { Card } from "#/shared/ui/shadcn/card";
import { textLinkClass } from "#/shared/ui/text-link";
import { GateFooter } from "./gate-footer";

/** Replaces the app once the deadline to accept the documents has passed. */
export function LegalOverdue({ gate }: { gate: AccountGateState }) {
  return (
    <CenteredPage
      title="Acceptance required to continue"
      description="The deadline to accept the updated legal documents has passed. Accept each document to use your account again."
    >
      {gate.pending.length > 0 ? (
        <Card className="gap-0 py-0">
          <ul className="divide-y divide-border">
            {gate.pending.map((status) => (
              <li
                key={status.kind}
                className="flex items-center justify-between gap-4 px-4 py-3.5"
              >
                <div className="min-w-0 space-y-0.5">
                  <p className="font-medium">{legalLabel(status.kind)}</p>
                  <p className="flex flex-wrap gap-x-2 text-xs text-muted-foreground">
                    <span className="tabular-nums">
                      Version {status.current_version}
                    </span>
                    <Link
                      to={legalUrl(status.kind)}
                      target="_blank"
                      className={textLinkClass}
                    >
                      Read document
                    </Link>
                  </p>
                </div>
                <Button
                  aria-label={`Accept ${legalLabel(status.kind)}`}
                  disabled={gate.busy}
                  onClick={() => gate.accept(status)}
                >
                  Accept
                </Button>
              </li>
            ))}
          </ul>
        </Card>
      ) : (
        gate.documentsLoaded && (
          <Button variant="outline" onClick={gate.refreshSession}>
            Refresh session
          </Button>
        )
      )}
      <FormError className="text-center">{gate.error}</FormError>
      <GateFooter gate={gate} />
    </CenteredPage>
  );
}
