import { removeProjectDomain } from "@trieoh/identityx-api";
import type { Project } from "@trieoh/identityx-api/schemas";
import { Button, Dialog, toast } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import { httpMessage } from "@/features/admin/shell/errors";
import { syncProjectCaches } from "@/features/projects/api/cache";
import { appQueryClient } from "@/shared/lib/query-client";

export function RemoveDomainDialog(props: {
  project: Project;
  organizationId?: string;
  close: () => void;
}) {
  const [removing, setRemoving] = createSignal(false);

  async function confirm() {
    if (removing()) return;
    setRemoving(true);
    try {
      const result = await removeProjectDomain(props.project.id);
      if (result.status !== 204) throw result;
      syncProjectCaches(
        appQueryClient,
        {
          ...props.project,
          domain: null,
          domain_verified_at: null,
          domain_checked_at: null,
          domain_check_failed_at: null,
          domain_record: null,
        },
        props.organizationId,
      );
      toast.success("Domain removed.");
      props.close();
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to remove domain.");
    } finally {
      setRemoving(false);
    }
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.close();
      }}
      title="Remove domain?"
      description={`Remove "${props.project.domain}" from this project? Verification will be dropped immediately.`}
      footer={
        <>
          <Button
            type="button"
            variant="ghost"
            disabled={removing()}
            onClick={() => props.close()}
          >
            Cancel
          </Button>
          <Button
            type="button"
            variant="destructive"
            disabled={removing()}
            onClick={() => void confirm()}
          >
            {removing() ? "Removing..." : "Remove domain"}
          </Button>
        </>
      }
    >
      <p class="text-sm text-muted-foreground">
        You can configure a new domain at any time.
      </p>
    </Dialog>
  );
}
