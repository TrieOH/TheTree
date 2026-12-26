import { createFileRoute } from "@tanstack/react-router";
import { AccountActions } from "#/features/account/ui/account-actions";
import { UsageAnalytics } from "#/features/account/ui/usage-analytics";

export const Route = createFileRoute("/admin/account")({
  component: AccountPage,
});

function AccountPage() {
  return (
    <div className="max-w-2xl space-y-6 px-6 py-4">
      <div>
        <h1 className="text-lg font-semibold tracking-tight">Account</h1>
        <p className="text-sm text-muted-foreground">
          Control usage analytics and your data.
        </p>
      </div>
      <UsageAnalytics />
      <AccountActions />
    </div>
  );
}
