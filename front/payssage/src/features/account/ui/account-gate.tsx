import { useAccountGate } from "@trieoh/front-core-react";
import type { ReactNode } from "react";
import { env } from "#/env";
import { accountRequest } from "#/integrations/auth/adapter";
import { BlockedAccount } from "./blocked-account";
import { LegalNotice } from "./legal-notice";
import { LegalOverdue } from "./legal-overdue";
import { SetPassword } from "./set-password";

const PUBLIC_PATHS = [
  "/terms",
  "/privacy",
  "/auth/verify",
  "/auth/reset",
  "/auth/forgot",
];

/** Shows the app, or what the account has to solve first. */
export function AccountGate({ children }: { children: ReactNode }) {
  const gate = useAccountGate({
    request: accountRequest,
    projectId: env.VITE_TRIEOH_AUTH_PROJECT_ID,
    publicPaths: PUBLIC_PATHS,
  });
  if (gate.screen === "blocked" && gate.block)
    return <BlockedAccount problem={gate.block} onLeave={gate.leave} />;
  if (gate.screen === "password") return <SetPassword gate={gate} />;
  if (gate.screen === "overdue") return <LegalOverdue gate={gate} />;
  return (
    <>
      {gate.hasNotice && <LegalNotice gate={gate} />}
      {children}
    </>
  );
}
