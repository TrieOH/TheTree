import { deleteOAuthProvider } from "@trieoh/identityx-api";
import type { OAuthProviderOutput } from "@trieoh/identityx-api/schemas";
import { Button, Dialog, toast } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import { httpMessage, httpStatus } from "@/features/admin/shell/errors";
import { appQueryClient } from "@/shared/lib/query-client";
import { oauthKeys } from "../api";

export function DeleteOAuthProviderDialog(props: {
  projectId: string;
  provider: OAuthProviderOutput;
  close: () => void;
}) {
  const [deleting, setDeleting] = createSignal(false);

  async function confirm() {
    if (deleting()) return;
    setDeleting(true);
    const providerId = props.provider.id;
    try {
      await deleteOAuthProvider(providerId);
      appQueryClient.setQueryData<OAuthProviderOutput[]>(
        oauthKeys.project(props.projectId),
        (prev) => prev?.filter((item) => item.id !== providerId) ?? [],
      );
      toast.success("OAuth provider removed.");
      props.close();
    } catch (err) {
      const status = httpStatus(err);
      toast.error(
        httpMessage(err) ??
          (status === 403
            ? "You don’t have permission to remove OAuth providers."
            : "Could not remove OAuth provider. Please try again."),
      );
    } finally {
      setDeleting(false);
    }
  }

  return (
    <Dialog
      open
      role="alertdialog"
      class="font-body sm:max-w-105"
      title={`Remove ${props.provider.provider} OAuth?`}
      description="Actors will no longer be able to sign in with this provider until you configure it again."
      preventClose={deleting()}
      onOpenChange={(open) => {
        if (!open && !deleting()) props.close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={deleting()} onClick={props.close}>
            Cancel
          </Button>
          <Button
            variant="destructive"
            disabled={deleting()}
            onClick={() => void confirm()}
          >
            {deleting() ? "Removing…" : "Remove provider"}
          </Button>
        </>
      }
    />
  );
}
