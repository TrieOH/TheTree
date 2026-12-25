import { createFileRoute } from "@tanstack/react-router";
import { AccountActions } from "@trieoh/front-core-react";
import { requireAuth } from "#/features/auths/lib/route-guard";
import { accountRequest } from "#/integrations/auth/adapter";

export const Route = createFileRoute("/account")({
  beforeLoad: (ctx) => requireAuth(ctx),
  component: () => (
    <main className="mx-auto max-w-xl p-8">
      <h1>Account</h1>
      <AccountActions request={accountRequest} />
      <a href="/admin">Back</a>
    </main>
  ),
});
