import { createFileRoute } from "@tanstack/solid-router";
import { LegalPage } from "@trieoh/front-core-solid";

export const Route = createFileRoute("/privacy")({
  component: () => (
    <LegalPage
      kind="privacy_policy"
      projectId={import.meta.env.VITE_TRIEOH_AUTH_PROJECT_ID}
    />
  ),
});
