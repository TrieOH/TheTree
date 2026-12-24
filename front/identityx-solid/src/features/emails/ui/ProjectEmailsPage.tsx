import type {
  EffectiveEmailTemplate,
  EmailTemplateKind,
} from "@trieoh/identityx-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import { cn } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import FileText from "~icons/lucide/file-text";
import KeyRound from "~icons/lucide/key-round";
import MailCheck from "~icons/lucide/mail-check";
import { Panel } from "@/features/admin/shell/Panel";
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
  const query = useQuery(() =>
    projectEmailTemplatesQueryOptions(props.projectId),
  );
  const [selectedKind, setSelectedKind] = createSignal<EmailTemplateKind>();
  const [resetting, setResetting] = createSignal<EffectiveEmailTemplate>();

  return (
    <section class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="font-heading text-xl font-semibold tracking-tight">
            Emails
          </h1>
          <p class="text-xs text-muted-foreground">
            Transactional email templates for this project.
          </p>
        </div>

        <Show when={query().data?.length}>
          <div
            role="tablist"
            aria-label="Email templates"
            class="flex w-full items-center gap-1 overflow-x-auto rounded-lg border border-border bg-card p-1 sm:w-auto"
          >
            <For each={query().data ?? []}>
              {(item) => {
                const selected = () =>
                  (selectedKind() ?? query().data?.[0]?.kind) === item.kind;
                const meta = EMAIL_KIND_META[item.kind];
                const Icon = kindIcons[item.kind];
                return (
                  <button
                    type="button"
                    role="tab"
                    aria-selected={selected() ? "true" : "false"}
                    onClick={() => setSelectedKind(item.kind)}
                    class={cn(
                      "inline-flex flex-1 shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-md px-2.5 py-1.5 text-xs font-medium transition-colors sm:flex-initial sm:px-3",
                      selected()
                        ? "bg-accent/15 text-foreground"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                  >
                    <Icon
                      class={cn(
                        "size-3.5 shrink-0",
                        selected() ? "text-accent" : "text-muted-foreground",
                      )}
                      aria-hidden="true"
                    />
                    {meta.title}
                    <Show when={item.source === "override"}>
                      <span
                        class="size-1.5 rounded-full bg-accent"
                        title="Custom override"
                      />
                    </Show>
                  </button>
                );
              }}
            </For>
          </div>
        </Show>
      </div>

      <Panel query={query}>
        {(items) => {
          const activeTemplate = () => {
            const list = items();
            const chosen = selectedKind();
            return list.find((item) => item.kind === chosen) ?? list[0];
          };

          return (
            <Show when={activeTemplate()}>
              {(template) => (
                <EmailTemplateEditor
                  projectId={props.projectId}
                  template={template()}
                  onReset={() => setResetting(template())}
                />
              )}
            </Show>
          );
        }}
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
