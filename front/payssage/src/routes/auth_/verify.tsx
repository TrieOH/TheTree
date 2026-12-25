import { createFileRoute } from "@tanstack/react-router";
import { EmailAction } from "@trieoh/front-core-react";

export const Route = createFileRoute("/auth_/verify")({
  component: () => <EmailAction mode="verify" />,
});
