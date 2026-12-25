import type { JSX } from "@solidjs/web";
import { useQuery } from "@trieoh/front-core-solid";
import { getFieldErrors } from "@trieoh/front-core-solid/effect-schema";
import { putEmailTemplate } from "@trieoh/identityx-api";
import type {
  EffectiveEmailTemplate,
  EmailTemplateKind,
} from "@trieoh/identityx-api/schemas";
import {
  Button,
  cn,
  DropdownMenu,
  type DropdownMenuItem,
  toast,
} from "@trieoh/ui-solid";
import { createEffect, createSignal, createUniqueId, Show } from "solid-js";
import Bold from "~icons/lucide/bold";
import Braces from "~icons/lucide/braces";
import ChevronDown from "~icons/lucide/chevron-down";
import Ellipsis from "~icons/lucide/ellipsis";
import Eye from "~icons/lucide/eye";
import FileCode from "~icons/lucide/file-code-2";
import Heading2 from "~icons/lucide/heading-2";
import Italic from "~icons/lucide/italic";
import Link2 from "~icons/lucide/link-2";
import Monitor from "~icons/lucide/monitor";
import MousePointerClick from "~icons/lucide/mouse-pointer-click";
import Pencil from "~icons/lucide/pencil";
import Plus from "~icons/lucide/plus";
import RotateCcw from "~icons/lucide/rotate-ccw";
import Save from "~icons/lucide/save";
import Smartphone from "~icons/lucide/smartphone";
import TriangleAlert from "~icons/lucide/triangle-alert";
import { actionError } from "@/features/admin/shell/errors";
import { SectionTabs } from "@/features/admin/shell/SectionTabs";
import { projectQueryOptions } from "@/features/projects/api";
import { appQueryClient } from "@/shared/lib/query-client";
import { CodeEditor, type CodeEditorHandle } from "@/shared/ui/CodeEditor";
import { emailKeys } from "../api";
import {
  ACTION_LINK,
  EMAIL_KIND_META,
  emailTemplateSchema,
  fillTemplate,
  renderEmailPreview,
  starterTemplate,
} from "../model";
import { tokenizeHtml } from "../model/tokenize-html";

type Draft = Partial<Record<"subject" | "body", string>>;

const PREVIEW_DELAY_MS = 250;
const endOfBody = (html: string) => {
  const at = html.lastIndexOf("</body>");
  return at < 0 ? html.length : at;
};
const bar =
  "flex h-[calc(var(--control-sm)+0.75rem)] items-center gap-2 border-b border-border px-2";
const paneHeight =
  "h-[max(20rem,calc(100dvh-26rem))] sm:h-[max(24rem,calc(100dvh-21rem))]";

/** One template: its subject, its HTML and how it will look. */
export function EmailTemplateEditor(props: {
  projectId: string;
  template: EffectiveEmailTemplate;
  onReset: () => void;
}) {
  const subjectId = createUniqueId();
  const [drafts, setDrafts] = createSignal<
    Partial<Record<EmailTemplateKind, Draft>>
  >({});
  // Below xl there is room for one side at a time.
  const [pane, setPane] = createSignal<"edit" | "preview">("edit");
  const [width, setWidth] = createSignal<"desktop" | "mobile">("desktop");
  const [saving, setSaving] = createSignal(false);
  const [errors, setErrors] = createSignal<Draft>({});
  let editor: CodeEditorHandle | undefined;

  const kind = () => props.template.kind;
  const meta = () => EMAIL_KIND_META[kind()];
  const draft = () => drafts()[kind()];
  const subject = () => draft()?.subject ?? props.template.subject;
  const body = () => draft()?.body ?? props.template.body;
  const custom = () => props.template.source === "override";
  const dirty = () =>
    subject() !== props.template.subject || body() !== props.template.body;
  const linkMissing = () => meta().needsLink && !body().includes(ACTION_LINK);

  function patch(change: Draft) {
    const current = kind();
    setErrors({});
    setDrafts((all) => ({ ...all, [current]: { ...all[current], ...change } }));
  }

  const project = useQuery(() => projectQueryOptions(props.projectId));
  const known = () => ({
    ProjectName: project().data?.name,
    ProjectDomain: project().data?.domain ?? undefined,
  });
  /** The subject as it arrives, when it isn't already what is written above. */
  const filledSubject = () => {
    const filled = fillTemplate(subject(), kind(), known());
    return filled === subject() ? undefined : filled;
  };
  const [preview, setPreview] = createSignal("");
  // Redrawing on every key makes the email blink.
  createEffect(
    () => ({ kind: kind(), html: renderEmailPreview(body(), kind(), known()) }),
    (next, before) => {
      const delay = before?.kind === next.kind ? PREVIEW_DELAY_MS : 0;
      const timer = setTimeout(() => setPreview(next.html), delay);
      return () => clearTimeout(timer);
    },
  );

  const bold = () => editor?.wrap("<strong>", "</strong>", "bold text");
  const italic = () => editor?.wrap("<em>", "</em>", "italic text");
  const link = () => (meta().needsLink ? ACTION_LINK : "https://");

  const insertItems = (): DropdownMenuItem[] => [
    { id: "variables", separator: true, label: "Variables" },
    ...meta().variables.map((variable) => ({
      id: variable.name,
      label: variable.label,
      icon: <Braces />,
      onSelect: () => editor?.wrap(`{{.${variable.name}}}`),
    })),
    { id: "html", separator: true, label: "HTML" },
    {
      id: "button",
      label: "Button",
      icon: <MousePointerClick />,
      onSelect: () =>
        editor?.wrap(
          `<a href="${link()}" style="display:inline-block;padding:12px 20px;border-radius:8px;background:#18181b;color:#ffffff;font-weight:600;text-decoration:none;">`,
          "</a>",
          "Continue",
        ),
    },
    {
      id: "link",
      label: "Link",
      icon: <Link2 />,
      onSelect: () =>
        editor?.wrap(`<a href="${link()}">`, "</a>", "Click here"),
    },
    {
      id: "heading",
      label: "Heading",
      icon: <Heading2 />,
      onSelect: () => editor?.wrap("<h2>", "</h2>", "Heading"),
    },
    { id: "bold", label: "Bold", icon: <Bold />, onSelect: bold },
    { id: "italic", label: "Italic", icon: <Italic />, onSelect: italic },
  ];

  const moreItems = (): DropdownMenuItem[] => [
    {
      id: "starter",
      label: "Start from a simple layout",
      icon: <FileCode />,
      onSelect: () => editor?.replace(starterTemplate(kind())),
    },
    ...(custom()
      ? [
        {
          id: "revert",
          label: "Revert to the built-in email",
          icon: <RotateCcw />,
          destructive: true,
          onSelect: props.onReset,
        },
      ]
      : []),
  ];

  async function save() {
    if (saving() || !dirty() || linkMissing()) return;
    const parsed = emailTemplateSchema.safeParse({
      subject: subject().trim(),
      body: body(),
    });
    if (!parsed.success) {
      setErrors(getFieldErrors(parsed));
      return;
    }
    setErrors({});
    setSaving(true);
    const saved = kind();
    try {
      const result = await putEmailTemplate(
        props.projectId,
        saved,
        parsed.data,
      );
      const updated: EffectiveEmailTemplate =
        result.status === 200 && result.data
          ? result.data
          : { kind: saved, ...parsed.data, source: "override" };
      appQueryClient.setQueryData<EffectiveEmailTemplate[]>(
        emailKeys.project(props.projectId),
        (all) =>
          all?.map((item) => (item.kind === saved ? updated : item)) ?? [
            updated,
          ],
      );
      setDrafts((all) => ({ ...all, [saved]: undefined }));
      toast.success("Email template saved.");
    } catch (error) {
      toast.error(
        actionError(error, "Could not save this template. Please try again.", {
          404: "Not found, or you no longer have access.",
          403: "You don’t have permission to edit email templates.",
        }),
      );
    } finally {
      setSaving(false);
    }
  }

  const status = () => {
    if (errors().body) return errors().body;
    if (dirty()) return "Unsaved changes";
    return custom() ? "Your own version" : "Built-in email";
  };

  return (
    <form
      class="overflow-hidden rounded-xl border border-border bg-card"
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
    >
      <div class="border-b border-border px-4 focus-within:bg-foreground/2">
        <div class="flex items-center gap-3">
          <label for={subjectId} class="text-xs text-muted-foreground">
            Subject
          </label>
          <input
            id={subjectId}
            name="subject"
            maxlength={200}
            autocomplete="off"
            disabled={saving()}
            value={subject()}
            aria-invalid={errors().subject ? "true" : undefined}
            aria-describedby={`${subjectId}-error`}
            onInput={(event) => patch({ subject: event.currentTarget.value })}
            class="h-12 min-w-0 flex-1 bg-transparent text-sm font-medium outline-none pointer-coarse:text-base"
          />
        </div>
        <p
          id={`${subjectId}-error`}
          role="status"
          class={errors().subject ? "pb-2.5 text-xs text-destructive" : ""}
        >
          {errors().subject}
        </p>
      </div>

      <div class="xl:grid xl:grid-cols-2 xl:divide-x xl:divide-border">
        <section aria-label="Email content" class="min-w-0">
          <div class={bar}>
            <div class="xl:hidden">
              <SectionTabs<"edit" | "preview">
                ariaLabel="Editor mode"
                value={pane()}
                onChange={setPane}
                items={[
                  { id: "edit", label: "Edit", icon: Pencil },
                  { id: "preview", label: "Preview", icon: Eye },
                ]}
              />
            </div>
            <span class="hidden px-2 text-xs text-muted-foreground xl:inline">
              HTML
            </span>
            <div
              class={cn(
                "ml-auto flex items-center gap-1",
                pane() === "preview" && "max-xl:hidden",
              )}
            >
              <DropdownMenu
                ariaLabel="Insert"
                align="end"
                width={256}
                shortcutScope="none"
                class="[&_[role=separator]:first-child]:hidden"
                disabled={saving()}
                items={insertItems()}
                trigger={(trigger) => (
                  <button {...trigger} type="button" class={barButton}>
                    <Plus class="size-3.5" aria-hidden="true" />
                    Insert
                    <ChevronDown class="size-3" aria-hidden="true" />
                  </button>
                )}
              />
              <DropdownMenu
                ariaLabel="More options"
                align="end"
                width={256}
                disabled={saving()}
                items={moreItems()}
                trigger={(trigger) => (
                  <button
                    {...trigger}
                    type="button"
                    aria-label="More options"
                    title="More options"
                    class={barButton}
                  >
                    <Ellipsis class="size-4" aria-hidden="true" />
                  </button>
                )}
              />
            </div>
          </div>
          {/* Each email has its own caret, scroll and undo history. */}
          <Show keyed when={kind()}>
            <CodeEditor
              ref={(handle) => {
                editor = handle;
              }}
              name="body"
              label="Email HTML"
              tokenize={tokenizeHtml}
              startAt={endOfBody}
              value={body()}
              disabled={saving()}
              invalid={linkMissing() || Boolean(errors().body)}
              shortcuts={{ b: bold, i: italic, s: () => void save() }}
              onInput={(value) => patch({ body: value })}
              class={cn(paneHeight, pane() === "preview" && "max-xl:hidden")}
            />
          </Show>
        </section>

        <section
          aria-label="Preview"
          class={cn("min-w-0", pane() === "edit" && "max-xl:hidden")}
        >
          <div
            class={cn(
              bar,
              "max-xl:h-auto max-xl:px-4 max-xl:py-1.5",
              !filledSubject() && "max-sm:hidden",
            )}
          >
            <p class="min-w-0 flex-1 truncate py-1 text-xs text-muted-foreground xl:px-2">
              Preview
              <Show when={filledSubject()}>
                {" · "}
                <span class="font-medium text-foreground">
                  {filledSubject()}
                </span>
              </Show>
            </p>
            <div
              role="group"
              aria-label="Preview width"
              class="hidden shrink-0 gap-1 sm:flex"
            >
              <WidthButton
                label="Desktop width"
                pressed={width() === "desktop"}
                onClick={() => setWidth("desktop")}
              >
                <Monitor class="size-3.5" aria-hidden="true" />
              </WidthButton>
              <WidthButton
                label="Phone width"
                pressed={width() === "mobile"}
                onClick={() => setWidth("mobile")}
              >
                <Smartphone class="size-3.5" aria-hidden="true" />
              </WidthButton>
            </div>
          </div>
          <div class={cn(paneHeight, "bg-background")}>
            <iframe
              title={`${meta().title} email preview`}
              sandbox=""
              srcdoc={preview()}
              class={cn(
                "mx-auto block h-full w-full transition-[max-width]",
                width() === "mobile"
                  ? "max-w-93.75 sm:border-x sm:border-border"
                  : "max-w-full",
              )}
            />
          </div>
        </section>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2.5 border-t border-border px-4 py-2.5">
        <div role="status" class="min-w-0 text-xs text-muted-foreground">
          <Show
            when={linkMissing()}
            fallback={
              <span class={errors().body ? "text-destructive" : ""}>
                {status()}
              </span>
            }
          >
            <span class="flex items-start gap-2 text-foreground">
              <TriangleAlert
                class="mt-px size-3.5 shrink-0 text-warning"
                aria-hidden="true"
              />
              <span>
                The email needs its link,{" "}
                <code class="font-mono text-accent">{ACTION_LINK}</code>, to be
                saved.{" "}
                <button
                  type="button"
                  class="font-medium text-accent hover:underline"
                  onClick={() => {
                    setPane("edit");
                    // The editor can't take the text while it is hidden.
                    setTimeout(() => editor?.wrap(ACTION_LINK));
                  }}
                >
                  Insert it
                </button>
              </span>
            </span>
          </Show>
        </div>
        <div class="ml-auto flex items-center gap-2">
          <Show when={dirty()}>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={saving()}
              onClick={() => {
                const current = kind();
                setErrors({});
                setDrafts((all) => ({ ...all, [current]: undefined }));
              }}
            >
              Discard
            </Button>
          </Show>
          <Button
            type="submit"
            size="sm"
            disabled={saving() || !dirty() || linkMissing()}
          >
            <Save class="size-4" aria-hidden="true" />
            {saving() ? "Saving…" : "Save"}
          </Button>
        </div>
      </div>
    </form>
  );
}

function WidthButton(props: {
  label: string;
  pressed: boolean;
  onClick: () => void;
  children: JSX.Element;
}) {
  return (
    <button
      type="button"
      aria-label={props.label}
      title={props.label}
      aria-pressed={props.pressed ? "true" : "false"}
      class={cn(barButton, "px-2 aria-pressed:bg-accent/15 aria-pressed:text-accent")}
      onClick={() => props.onClick()}
    >
      {props.children}
    </button>
  );
}

const barButton =
  "inline-flex h-[var(--control-sm)] items-center gap-1.5 rounded-md px-2.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-foreground/5 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50 aria-expanded:bg-foreground/5 aria-expanded:text-foreground";
