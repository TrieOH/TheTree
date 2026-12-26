import { useAccountActions } from "@trieoh/front-core-react";
import { useState } from "react";
import { accountRequest } from "#/integrations/auth/adapter";
import { FormError } from "#/shared/ui/form/form-error";
import { Button } from "#/shared/ui/shadcn/button";
import { ConfirmModal } from "#/widgets/modal/modal";

/** Exports the data and closes the account. `token` is for an account that can't have a session. */
export function AccountActions({ token }: { token?: string }) {
  const account = useAccountActions(accountRequest, token);
  const [confirming, setConfirming] = useState(false);

  const close = async () => {
    await account.close();
    setConfirming(false);
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          disabled={account.busy}
          onClick={account.download}
        >
          Download my data
        </Button>
        <Button
          variant="destructive"
          disabled={account.busy}
          onClick={() => setConfirming(true)}
        >
          Close account
        </Button>
      </div>
      <FormError>{account.error}</FormError>
      <ConfirmModal
        isOpen={confirming}
        onClose={() => !account.busy && setConfirming(false)}
        onConfirm={close}
        isLoading={account.busy}
        variant="destructive"
        title="Close your account?"
        description="You will be signed out everywhere. Download your data first if you want a copy."
        confirmText="Close account"
      />
    </div>
  );
}
