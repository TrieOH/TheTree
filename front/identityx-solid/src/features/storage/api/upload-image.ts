import { defaultTokenStore } from "@trieoh/identityx-sdk-ts";
import { Data, Effect, Schedule } from "effect";
import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";

const imageUploadResponseSchema = createSchema(
  Schema.Struct({
    approved: Schema.Boolean,
    key: Schema.optional(Schema.String),
  }),
);

export class ImageRejected extends Data.TaggedError("ImageRejected") {}
class UploadFailed extends Data.TaggedError("UploadFailed") {}
class NetworkError extends Data.TaggedError("NetworkError")<{
  cause: unknown;
}> {}

const retrySchedule = Schedule.exponential("150 millis").pipe(
  Schedule.jittered,
  Schedule.upTo({ times: 2 }),
);

export const uploadImageEffect = (image: Blob, field: string) =>
  Effect.gen(function* () {
    const token = defaultTokenStore.getAccessToken();
    if (!token) return yield* Effect.fail(new UploadFailed());
    const form = new FormData();
    form.append("field", field);
    form.append("file", image, "image.webp");
    const response = yield* Effect.tryPromise({
      try: () =>
        fetch("/storage/image/preprocess", {
          method: "POST",
          headers: { Authorization: "Bearer " + token },
          body: form,
        }),
      catch: (cause) => new NetworkError({ cause }),
    }).pipe(
      Effect.retry({
        schedule: retrySchedule,
        while: (error) => error._tag === "NetworkError",
      }),
    );
    if (!response.ok) return yield* Effect.fail(new UploadFailed());
    const raw = yield* Effect.tryPromise({
      try: () => response.json(),
      catch: () => new UploadFailed(),
    });
    const parsed = imageUploadResponseSchema.safeParse(raw);
    if (!parsed.success) return yield* Effect.fail(new UploadFailed());
    if (!parsed.data.approved) return yield* Effect.fail(new ImageRejected());
    if (!parsed.data.key?.startsWith("/storage/"))
      return yield* Effect.fail(new UploadFailed());
    return parsed.data.key;
  });

export function uploadImage(image: Blob, field = "pfpUrl") {
  return Effect.runPromise(uploadImageEffect(image, field));
}
