import { getFieldErrors } from "@trieoh/front-core-solid/effect-schema";
import { putEmailTemplate } from "@trieoh/identityx-api";
import type {
  EffectiveEmailTemplate,
  EmailTemplateKind,
} from "@trieoh/identityx-api/schemas";
import { Badge, Button, cn, InputLabel, Textarea, toast } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import Bold from "~icons/lucide/bold";
import Check from "~icons/lucide/check";
import Columns2 from "~icons/lucide/columns-2";
import Eye from "~icons/lucide/eye";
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
import Sparkles from "~icons/lucide/sparkles";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { httpMessage, httpStatus } from "@/features/admin/shell/errors";
import { appQueryClient } from "@/shared/lib/query-client";
import { emailKeys } from "../api";
import {
  EMAIL_KIND_META,
  emailTemplateSchema,
  renderEmailPreview,
} from "../model";

type EditorMode = "edit" | "split" | "preview";

export function EmailTemplateEditor(props: {
  projectId: string;
  template: EffectiveEmailTemplate;
  onReset: () => void;
}) {
  const [draft, setDraft] = createSignal<{
    kind: EmailTemplateKind;
    subject?: string;
    body?: string;
  }>();
  const [mode, setMode] = createSignal<EditorMode>("split");
  const [previewWidth, setPreviewWidth] = createSignal<"desktop" | "mobile">(
    "desktop",
  );
  const [previewLoaded, setPreviewLoaded] = createSignal(false);
  const [saving, setSaving] = createSignal(false);
  const [fieldErrors, setFieldErrors] = createSignal<
    Partial<Record<"subject" | "body", string>>
  >({});
  let bodyRef: HTMLTextAreaElement | undefined;

  const subject = () => {
    const d = draft();
    return d?.kind === props.template.kind && d.subject !== undefined
      ? d.subject
      : props.template.subject;
  };
  const body = () => {
    const d = draft();
    return d?.kind === props.template.kind && d.body !== undefined
      ? d.body
      : props.template.body;
  };
  const setSubject = (value: string) =>
    setDraft((prev) => ({
      ...(prev?.kind === props.template.kind ? prev : {}),
      kind: props.template.kind,
      subject: value,
    }));
  const setBody = (value: string) =>
    setDraft((prev) => ({
      ...(prev?.kind === props.template.kind ? prev : {}),
      kind: props.template.kind,
      body: value,
    }));

  const meta = () => EMAIL_KIND_META[props.template.kind];
  const isCustom = () => props.template.source === "override";
  const isDirty = () =>
    subject() !== props.template.subject || body() !== props.template.body;
  const missingLink = () =>
    (props.template.kind === "verify" || props.template.kind === "reset") &&
    !body().includes("{{.Link}}");

  function insertSnippet(before: string, after = "", placeholder = "") {
    const el = bodyRef;
    const current = body();
    if (!el) {
      setBody(current + before + placeholder + after);
      return;
    }
    const start = el.selectionStart ?? current.length;
    const end = el.selectionEnd ?? current.length;
    const selected = current.slice(start, end) || placeholder;
    const next =
      current.slice(0, start) + before + selected + after + current.slice(end);
    setBody(next);
    queueMicrotask(() => {
      el.focus();
      const cursorStart = start + before.length;
      el.setSelectionRange(cursorStart, cursorStart + selected.length);
    });
  }

  function applyStarterTemplate() {
    const title = meta().title;
    const starter = `<!doctype html>
<html>
  <body style="font-family:system-ui,-apple-system,sans-serif;background:#f4f4f5;padding:32px 16px;margin:0;color:#18181b;">
    <div style="max-width:520px;margin:0 auto;background:#ffffff;border-radius:12px;padding:32px;border:1px solid #e4e4e7;">
      <h1 style="margin:0 0 12px;font-size:20px;">${title}</h1>
      <p style="margin:0 0 24px;line-height:1.6;color:#52525b;">
        Click the button below to continue with {{.ProjectName}}.
      </p>
      <a href="{{.Link}}" style="display:inline-block;background:#18181b;color:#ffffff;text-decoration:none;padding:12px 20px;border-radius:8px;font-weight:600;font-size:14px;">
        Continue
      </a>
      <p style="margin:24px 0 0;font-size:12px;color:#71717a;">
        If you didn't request this email, you can safely ignore it.
      </p>
    </div>
  </body>
</html>`;
    setBody(starter);
  }

  async function save() {
    if (saving()) return;
    const parsed = emailTemplateSchema.safeParse({
      subject: subject().trim(),
      body: body(),
    });
    if (!parsed.success) {
      setFieldErrors(getFieldErrors(parsed));
      return;
    }
    setFieldErrors({});
    setSaving(true);
    const kind = props.template.kind;
    try {
      const result = await putEmailTemplate(props.projectId, kind, parsed.data);
      const updated: EffectiveEmailTemplate =
        result.status === 200 && result.data
          ? result.data
          : {
            kind,
            subject: parsed.data.subject,
            body: parsed.data.body,
            source: "override",
          };
      appQueryClient.setQueryData<EffectiveEmailTemplate[]>(
        emailKeys.project(props.projectId),
        (prev) =>
          prev?.map((item) => (item.kind === kind ? updated : item)) ?? [
            updated,
          ],
      );
      setDraft(undefined);
      toast.success("Email template saved.");
    } catch (err) {
      const status = httpStatus(err);
      toast.error(
        httpMessage(err) ??
        (status === 404 ? "Not found, or you no longer have access." : status === 403 ? "You don’t have permission to edit email templates."
          : "Could not save this template. Please try again."),
      );
    } finally {
      setSaving(false);
    }
  }

  const showEditor = () => mode() !== "preview";
  const showPreview = () => mode() !== "edit";

  return (
    <div class="flex min-w-0 flex-1 flex-col overflow-hidden rounded-xl border border-border bg-card">
      {/* Header bar */}
      <div class="flex flex-col gap-3 border-b border-border bg-background/30 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex flex-wrap items-center gap-2">
          <h2 class="font-heading text-sm font-semibold tracking-tight">
            {meta().title}
          </h2>
          <Badge
            variant={isCustom() ? "outline" : "muted"}
            class={
              isCustom() ? "border-accent/30 bg-accent/10 text-accent" : undefined
            }
          >
            {isCustom() ? "Custom" : "Default"}
          </Badge>
          <Show when={isDirty()}>
            <Badge variant="warning">Unsaved</Badge>
          </Show>
        </div>

        <div class="w-full sm:w-auto">
          <div class="grid w-full grid-cols-2 rounded-lg border border-border bg-background/70 p-0.5 sm:inline-flex sm:w-auto">
            <button
              type="button"
              class={cn(
                "inline-flex items-center justify-center gap-1.5 rounded-md px-2.5 py-1.5 text-xs font-medium transition-colors sm:py-1",
                mode() === "edit" || mode() === "split"
                  ? "bg-accent/15 text-foreground xl:bg-transparent xl:text-muted-foreground"
                  : "text-muted-foreground hover:text-foreground",
                mode() === "edit" && "xl:bg-accent/15 xl:text-foreground",
              )}
              onClick={() => setMode("edit")}
            >
              <Pencil class="size-3.5" aria-hidden="true" />
              Edit
            </button>
            <button
              type="button"
              class={cn(
                "hidden items-center justify-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors xl:inline-flex",
                mode() === "split"
                  ? "bg-accent/15 text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
              onClick={() => setMode("split")}
            >
              <Columns2 class="size-3.5" aria-hidden="true" />
              Split
            </button>
            <button
              type="button"
              class={cn(
                "inline-flex items-center justify-center gap-1.5 rounded-md px-2.5 py-1.5 text-xs font-medium transition-colors sm:py-1",
                mode() === "preview"
                  ? "bg-accent/15 text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
              onClick={() => setMode("preview")}
            >
              <Eye class="size-3.5" aria-hidden="true" />
              Preview
            </button>
          </div>
        </div>
      </div>

      {/* Main workspace */}
      <form
        class="flex flex-1 flex-col"
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <div
          class={cn(
            "grid flex-1 divide-y divide-border xl:divide-x xl:divide-y-0",
            mode() === "split" && "xl:grid-cols-2",
          )}
        >
          {/* Editor pane */}
          <div
            class={cn(
              "flex flex-col gap-3 p-4",
              !showEditor() && "hidden",
            )}
          >
              <InputLabel
                {...accessInput}
                name="subject"
                label="Subject"
                placeholder="Email subject line"
                required
                disabled={saving()}
                value={subject()}
                error={fieldErrors().subject}
                onInput={(event) => setSubject(event.currentTarget.value)}
              />

              <div class="flex flex-1 flex-col gap-2">
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="inline-flex flex-wrap items-center gap-1 rounded-lg border border-border bg-background/60 p-1">
                    <button
                      type="button"
                      title="Heading"
                      aria-label="Insert heading"
                      class="rounded-md p-1.5 text-muted-foreground transition-colors hover:bg-card hover:text-foreground"
                      onClick={() => insertSnippet("<h2>", "</h2>", "Heading")}
                    >
                      <Heading2 class="size-3.5" aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      title="Bold"
                      aria-label="Bold"
                      class="rounded-md p-1.5 text-muted-foreground transition-colors hover:bg-card hover:text-foreground"
                      onClick={() => insertSnippet("<strong>", "</strong>", "bold text")}
                    >
                      <Bold class="size-3.5" aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      title="Italic"
                      aria-label="Italic"
                      class="rounded-md p-1.5 text-muted-foreground transition-colors hover:bg-card hover:text-foreground"
                      onClick={() => insertSnippet("<em>", "</em>", "italic text")}
                    >
                      <Italic class="size-3.5" aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      title="Link"
                      aria-label="Insert link"
                      class="rounded-md p-1.5 text-muted-foreground transition-colors hover:bg-card hover:text-foreground"
                      onClick={() =>
                        insertSnippet('<a href="{{.Link}}">', "</a>", "Click here")
                      }
                    >
                      <Link2 class="size-3.5" aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      title="Action button"
                      aria-label="Insert CTA button"
                      class="rounded-md p-1.5 text-muted-foreground transition-colors hover:bg-card hover:text-foreground"
                      onClick={() =>
                        insertSnippet(
                          '<a href="{{.Link}}" style="display:inline-block;background:#18181b;color:#fff;text-decoration:none;padding:10px 18px;border-radius:8px;font-weight:600;">',
                          "</a>",
                          "Continue",
                        )
                      }
                    >
                      <MousePointerClick class="size-3.5" aria-hidden="true" />
                    </button>
                    <span class="mx-1 h-4 w-px bg-border" aria-hidden="true" />
                    <button
                      type="button"
                      class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-muted-foreground transition-colors hover:bg-card hover:text-accent"
                      onClick={applyStarterTemplate}
                    >
                      <Sparkles class="size-3" aria-hidden="true" />
                      HTML starter
                    </button>
                  </div>
                  <div class="flex flex-wrap items-center gap-1.5">
                    <For each={meta().variables} keyed={(v) => v.token}>
                      {(variable) => {
                        const used = () => body().includes(variable().token);
                        return (
                          <button
                            type="button"
                            class={cn(
                              "inline-flex items-center gap-1 rounded-md border px-2 py-0.5 font-mono text-xs transition-colors",
                              used()
                                ? "border-accent/40 bg-accent/10 text-accent"
                                : "border-border bg-background/60 text-muted-foreground hover:border-accent/60 hover:bg-accent/10 hover:text-accent",
                            )}
                            onClick={() => insertSnippet(variable().token)}
                          >
                            <Show
                              when={used()}
                              fallback={<Plus class="size-3" aria-hidden="true" />}
                            >
                              <Check class="size-3" aria-hidden="true" />
                            </Show>
                            {variable().token}
                          </button>
                        );
                      }}
                    </For>
                  </div>
                </div>
                <Show when={missingLink()}>
                  <div class="flex items-center justify-between gap-2 rounded-lg border border-warning/30 bg-warning/10 px-3 py-1.5 text-xs text-foreground">
                    <span>
                      Missing <code class="font-mono">{"{{.Link}}"}</code> —
                      users need this link to complete the action.
                    </span>
                    <button
                      type="button"
                      class="shrink-0 font-medium text-accent hover:underline"
                      onClick={() => insertSnippet("{{.Link}}")}
                    >
                      Insert
                    </button>
                  </div>
                </Show>
                <Textarea
                  ref={(el) => {
                    bodyRef = el;
                  }}
                  name="body"
                  rows={11}
                  disabled={saving()}
                  value={body()}
                  onInput={(event) => setBody(event.currentTarget.value)}
                  class="min-h-60 flex-1 font-mono text-xs leading-relaxed"
                  placeholder="Write your email template…"
                />
                <Show when={fieldErrors().body}>
                  <p class="text-xs text-destructive">{fieldErrors().body}</p>
                </Show>
              </div>
            </div>

          {/* Preview pane */}
          <div
            class={cn(
              "flex flex-col bg-background/40 p-4",
              !showPreview() && "hidden",
              mode() === "split" && "hidden xl:flex",
            )}
          >
              <div class="mb-3 flex items-center justify-between gap-2">
                <span class="text-xs font-medium text-muted-foreground">
                  Live preview
                </span>
                <div class="inline-flex rounded-md border border-border bg-card p-0.5">
                  <button
                    type="button"
                    aria-label="Desktop preview"
                    class={cn(
                      "rounded-sm p-1 transition-colors",
                      previewWidth() === "desktop"
                        ? "bg-accent/15 text-accent"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                    onClick={() => setPreviewWidth("desktop")}
                  >
                    <Monitor class="size-3.5" aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    aria-label="Mobile preview"
                    class={cn(
                      "rounded-sm p-1 transition-colors",
                      previewWidth() === "mobile"
                        ? "bg-accent/15 text-accent"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                    onClick={() => setPreviewWidth("mobile")}
                  >
                    <Smartphone class="size-3.5" aria-hidden="true" />
                  </button>
                </div>
              </div>

              <div
                class={cn(
                  "mx-auto flex w-full flex-1 flex-col overflow-hidden rounded-lg border border-border bg-card shadow-xs transition-all",
                  previewWidth() === "mobile" ? "max-w-93.75" : "max-w-full",
                )}
              >
                <div class="space-y-1 border-b border-border bg-background/60 px-3.5 py-2.5 text-xs">
                  <div class="flex items-center gap-2 truncate">
                    <span class="shrink-0 text-muted-foreground">Subject:</span>
                    <span class="truncate font-medium text-foreground">
                      {subject() || "(empty)"}
                    </span>
                  </div>
                  <div class="flex items-center gap-2 truncate text-xs text-muted-foreground">
                    <span class="shrink-0">To:</span>
                    <span class="truncate">user@example.com</span>
                  </div>
                </div>
                <iframe
                  title={`${meta().title} email preview`}
                  sandbox=""
                  srcdoc={renderEmailPreview(body(), props.template.kind)}
                  onLoad={() => setPreviewLoaded(true)}
                  class={cn(
                    "min-h-80 w-full flex-1 bg-transparent transition-opacity duration-150",
                    previewLoaded() ? "opacity-100" : "opacity-0",
                  )}
                />
              </div>
            </div>
        </div>

        {/* Footer actions */}
        <div class="flex flex-wrap items-center justify-between gap-2 border-t border-border bg-background/30 px-4 py-2.5">
          <div>
            <Show when={isCustom()}>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={saving()}
                onClick={props.onReset}
              >
                <RotateCcw class="size-4" aria-hidden="true" />
                Revert to default
              </Button>
            </Show>
          </div>
          <div class="flex items-center gap-2">
            <Show when={isDirty()}>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={saving()}
                onClick={() => {
                  setDraft(undefined);
                  setFieldErrors({});
                }}
              >
                Discard
              </Button>
            </Show>
            <Button type="submit" size="sm" disabled={saving() || !isDirty()}>
              <Save class="size-4" aria-hidden="true" />
              {saving() ? "Saving…" : "Save template"}
            </Button>
          </div>
        </div>
      </form>
    </div>
  );
}
