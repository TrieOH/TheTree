import type { QueryClient } from "@trieoh/front-core-solid";
import { configureForms } from "@gen/forms";
import { ruleTexts } from "@/errors";
import { problemText, type ProblemTexts } from "./api-response";

/** The text of what the API refused, for a form. */
export const formErrors =
  (failed: string, problems?: ProblemTexts) => (error: unknown) =>
    problemText(error, failed, problems);

/** What every generated form uses. A form can still have its own. */
export const setUpForms = (client: QueryClient) =>
  configureForms({
    client,
    errors: formErrors("Não foi possível salvar. Tente de novo."),
    rules: ruleTexts,
  });

/**
 * Whether these fields have something in them. The API reads an emptied field
 * of an edit as one to leave alone, so the form alone wouldn't complain.
 */
export const filled = (...values: unknown[]) =>
  values.every((value) => String(value ?? "").trim() !== "");
