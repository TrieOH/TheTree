import type {
  EffectiveEmailTemplate,
  EmailTemplateKind,
} from "@trieoh/identityx-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import { createSignal, Show } from "solid-js";
import FileText from "~icons/lucide/file-text";
import KeyRound from "~icons/lucide/key-round";
import MailCheck from "~icons/lucide/mail-check";
import { Panel } from "@/features/admin/shell/Panel";
import { SectionTabs } from "@/features/admin/shell/SectionTabs";
import { projectEmailTemplatesQueryOptions } from "../api";
import { EMAIL_KIND_META } from "../model";
import { EmailTemplateEditor } from "./EmailTemplateEditor";
import { ResetEmailTemplateDialog } from "./ResetEmailTemplateDialog";

const kindIcons: Record<EmailTemplateKind, typeof MailCheck> = {
  verify: MailCheck,
  reset: KeyRound,
  tos: FileText,
};

export function ProjectEmailsPage(props: { projectId: string }) {
  // Each project owns its drafts and reset dialog, including during an in-flight save.
  return (
    <Show keyed when={props.projectId}>
      {(id) => <ProjectEmails projectId={id} />}
    </Show>
  );
}

function ProjectEmails(props: { projectId: string }) {
  const query = useQuery(() =>
    projectEmailTemplatesQueryOptions(props.projectId),
  );
  const [selectedKind, setSelectedKind] = createSignal<EmailTemplateKind>();
  const [resetting, setResetting] = createSignal<EffectiveEmailTemplate>();

  const active = () => {
    const list = query().data ?? [];
    return list.find((item) => item.kind === selectedKind()) ?? list[0];
  };

  return (
    <section class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="space-y-0.5">
          <h1 class="font-heading text-xl font-semibold tracking-tight">
            Emails
          </h1>
          <p class="text-xs text-muted-foreground">
            {active()
              ? EMAIL_KIND_META[active().kind].description
              : "The emails this project sends to its users."}
          </p>
        </div>

        <Show when={active()}>
          {(template) => (
            <SectionTabs<EmailTemplateKind>
              ariaLabel="Email templates"
              value={template().kind}
              onChange={setSelectedKind}
              items={(query().data ?? []).map((item) => ({
                id: item.kind,
                label: EMAIL_KIND_META[item.kind].title,
                icon: kindIcons[item.kind],
              }))}
            />
          )}
        </Show>
      </div>

      <Panel query={query} what="email templates">
        {() => (
          <Show when={active()}>
            {(template) => (
              <EmailTemplateEditor
                projectId={props.projectId}
                template={template()}
                onReset={() => setResetting(template())}
              />
            )}
          </Show>
        )}
      </Panel>

      <Show keyed when={resetting()}>
        {(template) => (
          <ResetEmailTemplateDialog
            projectId={props.projectId}
            template={template}
            close={() => setResetting(undefined)}
          />
        )}
      </Show>
    </section>
  );
}
