import { InputLabel, toast } from "@trieoh/ui-solid";
import Globe from "~icons/lucide/globe";
import Layers from "~icons/lucide/layers";
import { CreateDirectoryEntryForm } from "@/features/admin/directory/CreateDirectoryEntryForm";
import { value } from "@/features/admin/shell/Settings";
import { httpMessage } from "@/features/admin/shell/errors";
import { createDirectoryProject } from "../api/mutations";

export function CreateProjectDialog(props: {
  organizationId?: string;
  close: () => void;
  created: () => void;
}) {
  async function submit({ name, identifier, data }: { name: string; identifier: string; data: FormData }) {
    try {
      await createDirectoryProject({
        name,
        brand_slug: identifier,
        organization_id: props.organizationId,
        domain: value(data, "domain") || undefined,
      });
      props.created();
      toast.success("Project created.");
      return true;
    } catch (error) {
      toast.error(httpMessage(error) ?? "Could not create this project. Please try again.");
      return false;
    }
  }

  return (
    <CreateDirectoryEntryForm
      title="New project"
      description={props.organizationId ? "Add a project to this organization." : "Create a standalone project for your app."}
      icon={<Layers class="size-5" aria-hidden="true" />}
      submitLabel="Create project"
      identifierLabel="Slug"
      maxIdentifierLength={32}
      validateIdentifier={(slug) => slug.length < 3 ? "Enter at least 3 characters." : undefined}
      close={props.close}
      onSubmit={submit}
    >
      <InputLabel
        variant="filled"
        shape="soft"
        inputClass="border-border focus:border-accent/70"
        name="domain"
        label="Domain (optional)"
        hint="You can verify ownership later."
        endAdornment={<Globe class="mx-3 size-4 text-muted-foreground" aria-hidden="true" />}
      />
    </CreateDirectoryEntryForm>
  );
}
