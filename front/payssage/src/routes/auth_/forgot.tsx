import { createFileRoute } from "@tanstack/react-router";
import { EmailAction } from "@trieoh/front-core-react";

export const Route = createFileRoute("/auth_/forgot")({
  component: () => <EmailAction mode="forgot" />,
});
