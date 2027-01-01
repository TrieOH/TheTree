import {
  getAnswerableForm,
  getForm,
  getFormVersion,
  listResponses,
  submitResponse,
  uploadFile,
} from "@trieoh/informd-api";
import { orvalData } from "@trieoh/api-client";
import type {
  AnswerableForm,
  Form,
  FormVersion,
  ResponsePage,
  SubmitRequest,
  FileUpload,
} from "@trieoh/informd-api/schemas";
import {
  fieldView,
  selectView,
  stepView,
} from "@/features/forms/model/draft-view";
import type { FormAnswerableI, FullFormI, FullStepI } from "../model";

export const submissionKeys = {
  full: (formId: string) => ["forms", formId, "full"] as const,
  answerable: (formId: string) => ["forms", formId, "answerable"] as const,
};

export const submitFormFn = (form: string, data: SubmitRequest) =>
  submitResponse(form, data, { public: true }).then(orvalData);

export async function uploadAnswerFile(
  form: string,
  version: number,
  question: string,
  file: File,
) {
  const upload = await uploadFile(
    form,
    {
      version,
      question_id: question,
      name: file.name,
      content_type: file.type || "application/octet-stream",
      size: file.size,
    },
    { public: true },
  ).then(orvalData<FileUpload>);
  const result = await fetch(upload.url, {
    method: "PUT",
    headers: upload.headers,
    body: file,
  });
  if (!result.ok) throw new Error("Could not upload the answer file.");
  return upload.file_id;
}

export async function getFullFormResponseDetailsFn(
  formId: string,
): Promise<FullFormI> {
  const form = await getForm(formId).then(orvalData<Form>);
  if (form.version === null) return { form, steps: [] };

  const versions = new Map<number, Promise<FormVersion>>();
  const version = (number: number) => {
    const saved = versions.get(number);
    if (saved) return saved;
    const pending = getFormVersion(formId, number).then(orvalData<FormVersion>);
    versions.set(number, pending);
    return pending;
  };
  const steps = new Map<string, FullStepI>();
  const addVersion = ({ definition }: FormVersion) => {
    definition.pages.forEach((page, index) => {
      let step = steps.get(page.id);
      if (!step) {
        step = { step: stepView(formId, page, index + 1), fields: [] };
        steps.set(page.id, step);
      }
      const fields = (step.fields ??= []);
      page.questions.forEach((question, position) => {
        if (!fields.some(({ field }) => field.id === question.id))
          fields.push({
            field: fieldView(page.id, question, position + 1),
            answers: [],
          });
      });
    });
  };
  addVersion(await version(form.version));

  let cursor: string | undefined;
  do {
    const page = await listResponses(formId, { cursor, limit: 200 }).then(
      orvalData<ResponsePage>,
    );
    for (const response of page.items) {
      const published = await version(response.version);
      addVersion(published);
      for (const oldPage of published.definition.pages) {
        const step = steps.get(oldPage.id);
        for (const question of oldPage.questions) {
          if (!Object.hasOwn(response.answers, question.id)) continue;
          const field = step?.fields?.find(
            (entry) => entry.field.id === question.id,
          );
          field?.answers?.push({
            responder: response.id,
            answer: {
              field_id: question.id,
              answered_at: response.finished_at ?? response.started_at,
              answer: response.answers[question.id],
            },
          });
        }
      }
    }
    cursor = page.next_cursor ?? undefined;
  } while (cursor);
  return { form, steps: [...steps.values()] };
}

export const allFormsResponsesQueryOptions = (formId: string) => ({
  queryKey: submissionKeys.full(formId),
  queryFn: () => getFullFormResponseDetailsFn(formId),
});

export async function getFormAnswerableFn(
  formId: string,
): Promise<FormAnswerableI> {
  const data = await getAnswerableForm(formId, { public: true }).then(
    orvalData<AnswerableForm>,
  );
  return {
    version: data.version,
    settings: data.settings,
    hidden: data.hidden ?? [],
    alreadyAnswered: data.already_answered,
    steps: data.pages.map((page, index) => ({
      next: page.next,
      paths: page.paths,
      step: stepView(formId, page, index + 1),
      fields: page.questions
        .filter((question) => question.type !== "note")
        .map((question, position) => ({
          showIf: question.show_if,
          field: fieldView(page.id, question, position + 1),
          field_select_config: question.select
            ? selectView(question.select)
            : undefined,
        })),
    })),
  };
}

export const allFormsAnswerableQueryOptions = (formId: string) => ({
  queryKey: submissionKeys.answerable(formId),
  queryFn: () => getFormAnswerableFn(formId),
});
