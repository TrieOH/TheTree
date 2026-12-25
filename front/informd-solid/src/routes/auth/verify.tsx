import { createFileRoute } from "@tanstack/solid-router";
import { EmailAction } from "@trieoh/front-core-solid";

export const Route = createFileRoute("/auth/verify")({
  component: () => <EmailAction reset={false} />,
});
