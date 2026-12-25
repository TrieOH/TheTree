import { createFileRoute } from "@tanstack/react-router";
import { LegalPage } from "@trieoh/front-core-react";
import { env } from "#/env";
import { accountRequest } from "#/integrations/auth/adapter";

export const Route = createFileRoute("/privacy")({
  component: () => (
    <LegalPage
      request={accountRequest}
      kind="privacy_policy"
      projectId={env.VITE_TRIEOH_AUTH_PROJECT_ID}
    />
  ),
});
