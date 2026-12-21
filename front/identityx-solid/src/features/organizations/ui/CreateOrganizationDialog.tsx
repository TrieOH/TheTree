import { toast } from "@trieoh/ui-solid";
import Building from "~icons/lucide/building-2";
import { CreateDirectoryEntryForm } from "@/features/admin/directory/CreateDirectoryEntryForm";
import { checkHandle, handleHelp } from "@/features/admin/shell/Settings";
import { httpMessage } from "@/features/admin/shell/errors";
import { handlePattern } from "@/features/profiles/api/handle";
import { createDirectoryOrganization } from "../api/mutations";

export function CreateOrganizationDialog(props: { close: () => void; created: () => void }) {
  async function submit({ name, identifier }: { name: string; identifier: string }) {
    try {
      if (!(await checkHandle(identifier))) return false;
      await createDirectoryOrganization({ name, slug: identifier });
      props.created();
      toast.success("Organization created.");
      return true;
    } catch (error) {
      toast.error(httpMessage(error) ?? "Could not create this organization. Please try again.");
      return false;
    }
  }

  return (
    <CreateDirectoryEntryForm
      title="New organization"
      description="Group projects and manage team access in one place."
      icon={<Building class="size-5" aria-hidden="true" />}
      submitLabel="Create organization"
      identifierLabel="Username"
      validateIdentifier={(handle) => handlePattern.test(handle) ? undefined : handleHelp}
      close={props.close}
      onSubmit={submit}
    />
  );
}
