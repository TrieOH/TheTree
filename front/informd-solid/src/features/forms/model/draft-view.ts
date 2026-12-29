import type {
  DraftPagesItem,
  DraftPagesItemQuestionsItem,
} from "@trieoh/informd-api/schemas";
import type {
  FieldI,
  FieldTypeI,
  FieldSelectConfigI,
} from "@/features/fields/model";
import type { StepI } from "@/features/steps/model";

export const stepView = (
  form_id: string,
  page: DraftPagesItem,
  position_hint: number,
): StepI => ({
  form_id,
  id: page.id,
  title: page.title,
  description: page.description,
  position_hint,
});

export const fieldView = (
  step_id: string,
  question: DraftPagesItemQuestionsItem,
  position_hint: number,
): FieldI => {
  const types = {
    text: "string",
    integer: "int",
    number: "float",
    boolean: "bool",
  } as const;
  return {
    step_id,
    position_hint,
    id: question.id,
    key: question.key,
    title: question.title,
    description: question.description,
    required: question.required,
    placeholder: question.placeholder,
    type: (types[question.type as keyof typeof types] ??
      question.type) satisfies FieldTypeI,
    default_value: question.default,
  };
};

export function selectView(
  select: NonNullable<DraftPagesItemQuestionsItem["select"]>,
): FieldSelectConfigI {
  const inline = select.display === "list";
  return {
    behaviour: select.multiple
      ? inline
        ? "checkbox"
        : "dropdown-checkbox"
      : inline
        ? "radio"
        : "dropdown-radio",
    options: select.options.map(({ id, label }) => ({ value: id, label })),
  };
}
