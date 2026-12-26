import { revokeAPIKey } from "@trieoh/identityx-api";
import type { APIKey } from "@trieoh/identityx-api/schemas";
import { Button, Checkbox, Dialog, toast } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import { actionError } from "@/features/admin/shell/errors";
import { appQueryClient } from "@/shared/lib/query-client";
import { apiKeyKeys } from "../api";

export function RevokeApiKeyDialog(props: {
  projectId: string;
  apiKey: APIKey;
  subjectType?: string;
  close: () => void;
}) {
  const [revokeMade, setRevokeMade] = createSignal(false);
  const [revoking, setRevoking] = createSignal(false);

  const canCascade = () =>
    props.subjectType
      ? props.subjectType === "service" || props.subjectType === "machine"
      : props.apiKey.created_with == null;

  async function confirm() {
    if (revoking()) return;
    setRevoking(true);
    const keyId = props.apiKey.id;
    try {
      await revokeAPIKey(
        props.projectId,
        keyId,
        canCascade() && revokeMade() ? { revoke_made: true } : undefined,
      );
      const revokedAt = new Date().toISOString();
      appQueryClient.setQueryData<APIKey[]>(
        apiKeyKeys.project(props.projectId),
        (prev) =>
          prev?.map((item) =>
            item.id === keyId ? { ...item, revoked_at: revokedAt } : item,
          ) ?? [],
      );
      if (revokeMade())
        void appQueryClient.invalidateQueries({
          queryKey: apiKeyKeys.project(props.projectId),
        });
      toast.success("API key revoked.");
      props.close();
    } catch (err) {
      toast.error(
        actionError(err, "Could not revoke this API key. Please try again.", {
          404: "Not found, or you no longer have access.",
          403: "You don’t have permission to revoke API keys.",
        }),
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
    >
      {canCascade() && (
        <Checkbox
          variant="plain"
          position="left"
          alignment="start"
          label="This key was exposed. Also revoke all keys created with it."
          checked={revokeMade()}
          onChange={setRevokeMade}
          disabled={revoking()}
        />
      )}
    </Dialog>
  );
}
