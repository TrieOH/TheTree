import { deleteEmailTemplate } from "@trieoh/identityx-api";
import type { EffectiveEmailTemplate } from "@trieoh/identityx-api/schemas";
import { Button, Dialog, toast } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import { actionError } from "@/features/admin/shell/errors";
import { appQueryClient } from "@/shared/lib/query-client";
import { emailKeys } from "../api";
import { EMAIL_KIND_META } from "../model";

export function ResetEmailTemplateDialog(props: {
  projectId: string;
  template: EffectiveEmailTemplate;
  close: () => void;
}) {
  const [resetting, setResetting] = createSignal(false);

  async function confirm() {
    if (resetting()) return;
    setResetting(true);
    const kind = props.template.kind;
    try {
      await deleteEmailTemplate(props.projectId, kind);
      await appQueryClient.invalidateQueries({
        queryKey: emailKeys.project(props.projectId),
      });
      toast.success("Template reverted to default.");
      props.close();
    } catch (err) {
      toast.error(
        actionError(err, "Could not reset this template. Please try again.", {
          404: "Not found, or you no longer have access.",
          403: "You don’t have permission to reset email templates.",
        }),
      );
    } finally {
      setResetting(false);
    }
  }

  return (
    <Dialog
      open
      role="alertdialog"
      class="font-body sm:max-w-105"
      title={`Revert "${EMAIL_KIND_META[props.template.kind].title}" to default?`}
      description="Your custom subject and body for this template will be deleted and replaced by the built-in IdentityX default."
      preventClose={resetting()}
      onOpenChange={(open) => {
        if (!open && !resetting()) props.close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={resetting()} onClick={props.close}>
            Cancel
          </Button>
          <Button
            variant="destructive"
            disabled={resetting()}
            onClick={() => void confirm()}
          >
            {resetting() ? "Reverting…" : "Revert to default"}
          </Button>
        </>
      }
    />
  );
}
