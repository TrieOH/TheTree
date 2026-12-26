import { createSignal } from "solid-js";
import { getFieldErrors } from "@trieoh/front-core-solid/effect-schema";
import type { EffectiveEmailTemplate, EmailTemplateKind } from "@trieoh/identityx-api/schemas";
import { toast } from "@trieoh/ui-solid";
import { actionError } from "@/features/admin/shell/errors";
import { saveEmailTemplate } from "../api";
import { ACTION_LINK, EMAIL_KIND_META, emailTemplateSchema } from "../model";

type Draft = Partial<Pick<EffectiveEmailTemplate, "subject" | "body">>;

export function useEmailDraft(
  projectId: () => string,
  template: () => EffectiveEmailTemplate,
) {
  const [drafts, setDrafts] = createSignal<Partial<Record<EmailTemplateKind, Draft>>>({});
  const [saving, setSaving] = createSignal(false);
  const [errors, setErrors] = createSignal<{ kind: EmailTemplateKind; fields: Draft }>();
  const kind = () => template().kind;
  const draft = () => drafts()[kind()];
  const subject = () => draft()?.subject ?? template().subject;
  const body = () => draft()?.body ?? template().body;
  const dirty = () => subject() !== template().subject || body() !== template().body;
  const linkMissing = () => EMAIL_KIND_META[kind()].needsLink && !body().includes(ACTION_LINK);
  const fieldErrors = (): Draft => {
    const current = errors();
    return current?.kind === kind() ? current.fields : {};
  };

  function patch(change: Draft) {
    const current = kind();
    setErrors(undefined);
    setDrafts((all) => ({ ...all, [current]: { ...all[current], ...change } }));
  }

  function discard() {
    const current = kind();
    setErrors(undefined);
    setDrafts((all) => ({ ...all, [current]: undefined }));
  }

  async function save() {
    if (saving() || !dirty() || linkMissing()) return;
    const parsed = emailTemplateSchema.safeParse({
      subject: subject().trim(),
      body: body(),
    });
    if (!parsed.success) {
      setErrors({ kind: kind(), fields: getFieldErrors(parsed) });
      return;
    }
    setErrors(undefined);
    setSaving(true);
    const saved = kind();
    const submitted = draft();
    try {
      await saveEmailTemplate(projectId(), saved, parsed.data);
      setDrafts((all) =>
        all[saved] === submitted ? { ...all, [saved]: undefined } : all,
      );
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

  return { kind, subject, body, dirty, linkMissing, saving, errors: fieldErrors, patch, discard, save };
}
