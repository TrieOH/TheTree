import type { StepCreateI, StepUpdateI } from "../model";
import { changeDraft, draftPage, readDraft } from "@/features/forms/api/draft";
import { stepView } from "@/features/forms/model/draft-view";

export const stepKeys = {
  all: (formId: string) => ["forms", formId, "steps"] as const,
};

export async function createStepFn(data: StepCreateI, form: string) {
  const id = crypto.randomUUID();
  const saved = await changeDraft(form, (draft) => {
    draft.pages.splice(Math.max(0, data.position_hint - 1), 0, {
      id,
      title: data.title,
      description: data.description ?? undefined,
      questions: [],
    });
  });
  return stepView(
    form,
    draftPage(saved, id),
    saved.pages.findIndex((page) => page.id === id) + 1,
  );
}

export async function bulkEditStepsFn(updates: StepUpdateI[], form: string) {
  await changeDraft(form, (draft) => {
    const positions = new Map(
      draft.pages.map((page, index) => [page.id, index + 1]),
    );
    for (const update of updates) {
      const page = draftPage(draft, update.id);
      page.title = update.title;
      page.description = update.description ?? undefined;
      positions.set(page.id, update.position_hint);
    }
    draft.pages.sort((a, b) => positions.get(a.id)! - positions.get(b.id)!);
  });
}

export const getAllFormStepsFn = async (form: string) =>
  (await readDraft(form)).pages.map((page, index) =>
    stepView(form, page, index + 1),
  );

export const allFormsStepsQueryOptions = (formId: string) => ({
  queryKey: stepKeys.all(formId),
  queryFn: () => getAllFormStepsFn(formId),
});
