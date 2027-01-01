import { toast } from "@trieoh/ui-solid";
import { Data, Effect } from "effect";
import { problemText, type ProblemTexts } from "./api-response";

/** Something that didn't work, with what to tell the person about it. */
export class Problem extends Data.TaggedError("Problem")<{
  readonly text: string;
  readonly cause?: unknown;
}> {}

/** One call of an action, and what to say if it fails. */
export const ask = <A>(
  call: () => Promise<A>,
  failed: string | ((cause: unknown) => string),
  problems?: ProblemTexts,
) =>
  Effect.tryPromise({
    try: call,
    catch: (cause) =>
      new Problem({
        cause,
        text:
          typeof failed === "string"
            ? problemText(cause, failed, problems)
            : failed(cause),
      }),
  });

/** Does what the person asked for, and tells them how it went. */
export const act = <A>(
  work: Effect.Effect<A, Problem>,
  options: {
    /** Said when it works. */
    done?: string;
    after?: (answer: A) => void;
    /** For a form that shows the problem in it, in place of the toast. */
    onProblem?: (text: string, cause: unknown) => void;
  } = {},
) =>
  Effect.runPromise(
    Effect.match(work, {
      onSuccess: (answer) => {
        if (options.done) toast.success(options.done);
        options.after?.(answer);
      },
      onFailure: ({ text, cause }) => {
        if (options.onProblem) options.onProblem(text, cause);
        else toast.error(text);
      },
    }),
  );
