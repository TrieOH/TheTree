import { Predicate } from "effect";

/** Given by the query, to stop the request when nobody waits for it. */
export type Signal = { signal: AbortSignal };

type Answer = { status: number; data?: unknown };
type DataOf<R> =
  Extract<R, { status: 200 | 201 }> extends { data: infer D } ? D : never;

export async function dataOf<R extends Answer>(request: Promise<R>) {
  const response = await request;
  if (response.status !== 200 && response.status !== 201) throw response;
  return (response as Answer).data as DataOf<R>;
}
type ItemsOf<R> = DataOf<R> extends { items: infer Items } ? Items : never;
/** For the lists that come whole. */
export async function itemsOf<R extends Answer>(request: Promise<R>) {
  const list = (await dataOf(request)) as { items: ItemsOf<R> };
  return list.items;
}
/** For the endpoints that answer with nothing. */
export async function done(request: Promise<Answer>) {
  const response = await request;
  if (response.status !== 204) throw response;
}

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

/** What to say about each problem of the API, by its own name. */
export type ProblemTexts = Partial<Record<string, string>>;

export function problemText(
  error: unknown,
  fallback: string,
  problems: ProblemTexts = {},
) {
  const known = problems[problemId(error) ?? ""];
  if (known) return known;
  return httpStatus(error) === 403
    ? "Sua permissão nesta carteira não inclui essa ação."
    : fallback;
}
