import type { AccountGateState } from "@trieoh/front-core-react";
import { Button } from "#/shared/ui/shadcn/button";
import { Separator } from "#/shared/ui/shadcn/separator";
import { AccountActions } from "./account-actions";
import { UsageAnalytics } from "./usage-analytics";

/** What the person can still do when the app is closed to them. */
export function GateFooter({ gate }: { gate: AccountGateState }) {
  return (
    <>
      {gate.documentsFailed && (
        <Button variant="outline" onClick={gate.reloadDocuments}>
          Retry loading documents
        </Button>
      )}
      <Separator />
      <UsageAnalytics />
      <AccountActions />
      <Button
        variant="ghost"
        className="self-start"
        onClick={() => void gate.signOut()}
      >
        Sign out
      </Button>
    </>
  );
}
