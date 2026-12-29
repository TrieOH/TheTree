import { Predicate } from "effect";
import { errorText } from "@/errors";

/** The generated client rejects with the API's answer inside an envelope. */
const answerIn = (error: unknown) =>
  Predicate.hasProperty(error, "envelope") ? error.envelope : error;

export function httpStatus(error: unknown) {
  const answer = answerIn(error);
  if (Predicate.hasProperty(answer, "code") && Predicate.isNumber(answer.code))
    return answer.code;
  return Predicate.hasProperty(error, "status") &&
    Predicate.isNumber(error.status)
    ? error.status
    : undefined;
}

/** The API's own name for what went wrong, like `refund-too-much`. */
export function problemId(error: unknown) {
  const answer = answerIn(error);
  return Predicate.hasProperty(answer, "error_id") &&
    Predicate.isString(answer.error_id)
    ? answer.error_id
    : undefined;
}

/** What a page says in its own words, by the name of the problem. */
export type ProblemTexts = Partial<Record<string, string>>;

export function problemText(
  error: unknown,
  fallback: string,
  problems: ProblemTexts = {},
) {
  const known = problems[problemId(error) ?? ""];
  if (known) return known;
  return errorText(
    error,
    httpStatus(error) === 403
      ? "Sua permissão nesta carteira não inclui essa ação."
      : fallback,
  );
}
