import { createFileRoute } from "@tanstack/solid-router";
import { EmailAction } from "@trieoh/front-core-solid";

export const Route = createFileRoute("/auth/reset")({
  component: () => <EmailAction reset={true} />,
});
