import type { AnswerableFormPagesItemPathsItem } from "@trieoh/informd-api/schemas";
import type { FieldAnswerableI, StepAnswerableI } from "./index";

export const isEmpty = (value: unknown) =>
  value == null || value === "" || (Array.isArray(value) && value.length === 0);

export function answerValue(
  question: FieldAnswerableI,
  value: unknown,
): unknown {
  if (isEmpty(value)) return undefined;
  const { type } = question.field;
  if (
    type === "int" ||
    type === "float" ||
    type === "rating" ||
    type === "scale"
  ) {
    const numeric = Number(value);
    return Number.isFinite(numeric) ? numeric : undefined;
  }
  if (type === "datetime" && typeof value === "string") {
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? undefined : date.toISOString();
  }
  if (type === "select" && Array.isArray(value)) {
    const behaviour = question.field_select_config?.behaviour;
    return behaviour === "checkbox" || behaviour === "dropdown-checkbox"
      ? value
      : value[0];
  }
  return value;
}

function holds(
  condition: AnswerableFormPagesItemPathsItem["when"],
  answers: Map<string, unknown>,
) {
  const value = answers.get(condition.question_id);
  const expected: readonly unknown[] = condition.values ?? [];
  const chosen = Array.isArray(value) ? value : [value];
  const matches = expected.some((item) => chosen.includes(item));
  switch (condition.op) {
    case "answered":
      return answers.has(condition.question_id);
    case "not_answered":
      return !answers.has(condition.question_id);
    case "is":
      return answers.has(condition.question_id) && matches;
    case "is_not":
      return !matches;
    case "at_least":
      return (
        typeof value === "number" &&
        typeof expected[0] === "number" &&
        value >= expected[0]
      );
    case "at_most":
      return (
        typeof value === "number" &&
        typeof expected[0] === "number" &&
        value <= expected[0]
      );
  }
}

export function answerPath(
  pages: StepAnswerableI[],
  data: Record<string, unknown>,
) {
  const answers = new Map<string, unknown>();
  const result: StepAnswerableI[] = [];
  for (let index = 0; index < pages.length;) {
    const page = pages[index];
    const fields = page.fields.filter((question) => {
      const visibility = question.showIf;
      if (
        visibility &&
        !(visibility.match === "any"
          ? visibility.conditions.some((condition) => holds(condition, answers))
          : visibility.conditions.every((condition) =>
              holds(condition, answers),
            ))
      )
        return false;
      const value = answerValue(question, data[question.field.id]);
      if (value !== undefined) answers.set(question.field.id, value);
      return true;
    });
    if (fields.length) result.push({ ...page, fields });
    const next =
      page.paths?.find((rule) => holds(rule.when, answers))?.go_to ?? page.next;
    if (next?.end) break;
    const destination = next?.page_id
      ? pages.findIndex(({ step }) => step.id === next.page_id)
      : index + 1;
    if (destination <= index) break;
    index = destination;
  }
  return result;
}
