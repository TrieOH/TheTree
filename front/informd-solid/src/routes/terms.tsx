import { createFileRoute } from "@tanstack/solid-router";
import { LegalPage } from "@trieoh/front-core-solid";

export const Route = createFileRoute("/terms")({
  component: () => (
    <LegalPage
      kind="terms"
      projectId={import.meta.env.VITE_TRIEOH_AUTH_PROJECT_ID}
    />
  ),
});
