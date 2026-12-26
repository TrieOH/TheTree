import { Link } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import type { LegalLanguage } from "@trieoh/identityx-api/schemas";
import { Checkbox, InputLabel, ToggleGroup, toast } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import ExternalLink from "~icons/lucide/external-link";
import Globe from "~icons/lucide/globe";
import Layers from "~icons/lucide/layers";
import { CreateDirectoryEntryForm } from "@/features/admin/directory/CreateDirectoryEntryForm";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { value } from "@/features/admin/shell/Settings";
import { httpMessage } from "@/features/admin/shell/errors";
import { platformLegalDocumentQueryOptions } from "@/features/tos/api";
import { createDirectoryProject } from "../api/mutations";

export function CreateProjectDialog(props: {
  organizationId?: string;
  close: () => void;
  created: () => void;
}) {
  const [agreementAccepted, setAgreementAccepted] = createSignal(false);
  const [agreementLanguage, setAgreementLanguage] =
    createSignal<LegalLanguage>("pt");

  const agreementQuery = useQuery(() =>
    platformLegalDocumentQueryOptions("project_agreement"),
  );

  async function submit({
    name,
    identifier,
    data,
  }: {
    name: string;
    identifier: string;
    data: FormData;
  }) {
    const agreement = agreementQuery().data;
    if (agreement && !agreementAccepted()) {
      toast.error("Please accept the Project Agreement to create a project.");
      return false;
    }
    try {
      await createDirectoryProject({
        name,
        brand_slug: identifier,
        organization_id: props.organizationId,
        domain: value(data, "domain") || undefined,
        description: value(data, "description") || undefined,
        support_email: value(data, "support_email") || undefined,
        legal_name: value(data, "legal_name") || undefined,
        tax_id: value(data, "tax_id") || undefined,
        ...(agreement && agreementAccepted()
          ? {
              agreement_version: agreement.version,
              agreement_language: agreementLanguage(),
            }
          : {}),
      });
      props.created();
      toast.success("Project created.");
      return true;
    } catch (error) {
      toast.error(
        httpMessage(error) ??
          "Could not create this project. Please try again.",
      );
      return false;
    }
  }

  return (
    <CreateDirectoryEntryForm
      title="New project"
      description={
        props.organizationId
          ? "Add a project to this organization."
          : "Create a standalone project for your app."
      }
      icon={<Layers class="size-5" aria-hidden="true" />}
      submitLabel="Create project"
      identifierLabel="Slug"
      maxIdentifierLength={32}
      validateIdentifier={(slug) =>
        slug.length < 3 ? "Enter at least 3 characters." : undefined
      }
      close={props.close}
      onSubmit={submit}
    >
      <div class="space-y-5">
        <InputLabel
          {...accessInput}
          name="description"
          label="Description (optional)"
          maxlength={500}
        />
        <InputLabel
          {...accessInput}
          name="domain"
          label="Domain (optional)"
          hint="You can verify ownership later."
          endAdornment={
            <Globe
              class="mx-3 size-4 text-muted-foreground"
              aria-hidden="true"
            />
          }
        />

        <div class="space-y-4 border-t border-border pt-5">
          <div>
            <h3 class="font-heading text-sm font-semibold tracking-tight">
              Verification details
            </h3>
            <p class="mt-0.5 text-xs text-muted-foreground">
              Enter a support email and the legal name and tax ID of the person
              or company responsible for the project.
            </p>
          </div>
          <InputLabel
            {...accessInput}
            name="support_email"
            type="email"
            label="Support email"
          />
          <div class="grid gap-4 sm:grid-cols-2">
            <InputLabel
              {...accessInput}
              name="legal_name"
              label="Legal name"
              maxlength={200}
            />
            <InputLabel {...accessInput} name="tax_id" label="CPF or CNPJ" />
          </div>
        </div>

        <Show when={agreementQuery().data}>
          {(doc) => (
            <div class="overflow-hidden rounded-xl border border-border bg-background/60 text-xs">
              <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-3.5 py-2.5">
                <Link
                  to="/legal/$kind"
                  params={{ kind: "project_agreement" }}
                  target="_blank"
                  class="inline-flex items-center gap-1.5 font-medium text-foreground hover:text-accent"
                >
                  Project Agreement
                  <span class="font-mono text-[11px] text-muted-foreground">
                    v{doc().version}
                  </span>
                  <ExternalLink class="size-3" aria-hidden="true" />
                </Link>
                <Show when={doc().languages.length > 1}>
                  <ToggleGroup<LegalLanguage>
                    ariaLabel="Agreement language"
                    items={doc().languages.map((lang) => ({
                      value: lang.language,
                      label: lang.language.toUpperCase(),
                    }))}
                    value={agreementLanguage()}
                    onChange={setAgreementLanguage}
                    class="gap-1 [&>button]:h-6 [&>button]:px-2 [&>button]:text-[11px]"
                  />
                </Show>
              </div>
              <div class="px-3.5 py-3">
                <Checkbox
                  variant="plain"
                  position="left"
                  size="sm"
                  class="justify-end"
                  checked={agreementAccepted()}
                  onChange={setAgreementAccepted}
                  label="I have read and accept the Project Agreement."
                />
              </div>
            </div>
          )}
        </Show>
      </div>
    </CreateDirectoryEntryForm>
  );
}
