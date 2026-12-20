import { revokeAPIKey } from "@trieoh/identityx-api";
import type { APIKey } from "@trieoh/identityx-api/schemas";
import { Button, Dialog, toast } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import { httpMessage, httpStatus } from "@/features/admin/shell/errors";
import { appQueryClient } from "@/shared/lib/query-client";
import { apiKeyKeys } from "../api";

export function RevokeApiKeyDialog(props: {
  projectId: string;
  apiKey: APIKey;
  close: () => void;
}) {
  const [revoking, setRevoking] = createSignal(false);

  async function confirm() {
    if (revoking()) return;
    setRevoking(true);
    const keyId = props.apiKey.id;
    try {
      await revokeAPIKey(props.projectId, keyId);
      const revokedAt = new Date().toISOString();
      appQueryClient.setQueryData<APIKey[]>(
        apiKeyKeys.project(props.projectId),
        (prev) =>
          prev?.map((item) =>
            item.id === keyId ? { ...item, revoked_at: revokedAt } : item,
          ) ?? [],
      );
      toast.success("API key revoked.");
      props.close();
    } catch (err) {
      const status = httpStatus(err);
      toast.error(
        httpMessage(err) ??
          (status === 404 ? "Not found, or you no longer have access." : status === 403 ? "You don’t have permission to revoke API keys."
            : "Could not revoke this API key. Please try again."),
      );
    } finally {
      setRevoking(false);
    }
  }

  return (
    <Dialog
      open
      role="alertdialog"
      class="font-body sm:max-w-105"
      title={`Revoke "${props.apiKey.name}"?`}
      description="Any service or integration using this key will immediately stop authenticating."
      preventClose={revoking()}
      onOpenChange={(open) => {
        if (!open && !revoking()) props.close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={revoking()} onClick={props.close}>
            Cancel
          </Button>
          <Button
            variant="destructive"
            disabled={revoking()}
            onClick={() => void confirm()}
          >
            {revoking() ? "Revoking…" : "Revoke key"}
          </Button>
        </>
      }
    />
  );
}
