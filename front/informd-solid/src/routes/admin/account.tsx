import { createFileRoute } from "@tanstack/solid-router";
import { AccountActions } from "@trieoh/front-core-solid";
import { PageHeader } from "@trieoh/ui-solid";

export const Route = createFileRoute("/admin/account")({
  component: () => (
    <div class="max-w-2xl p-4 sm:p-6">
      <PageHeader
        title="Account"
        description="Control usage analytics and your data."
        class="mb-2"
      />
      <AccountActions locale="en" onSignOut={() => location.replace("/")} />
    </div>
  ),
});
