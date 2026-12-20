import { createFileRoute } from "@tanstack/solid-router";
import { AccountForm } from "@trieoh/front-core-solid";
export const Route = createFileRoute("/confirm-email-change")({
  component: () => <AccountForm locale="pt" confirmEmail />,
});
