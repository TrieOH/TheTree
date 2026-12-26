import { createFileRoute } from "@tanstack/react-router";
import { LegalPage } from "#/features/account/ui/legal-page";

export const Route = createFileRoute("/privacy")({
  component: () => <LegalPage kind="privacy_policy" />,
});
