import { Schema } from "@trieoh/front-core-solid/effect-schema";
import { Effect } from "effect";

/** One of these values in the URL. Anything else there is the same as nothing. */
export const choice = <const T extends string>(values: readonly T[]) =>
  Schema.optional(
    Schema.UndefinedOr(Schema.Literals(values)).pipe(
      Schema.catchDecoding(() => Effect.succeedSome(undefined)),
    ),
  );
