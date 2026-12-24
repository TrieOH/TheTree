import { encodeImage, isRasterImageType, postImageForModeration, putSignedUpload } from "@trieoh/front-core/storage/browser";
import { Data, Effect, Schedule } from "effect";
import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";

const imageUploadResponseSchema = createSchema(
  Schema.Struct({
    approved: Schema.Boolean,
    key: Schema.optional(Schema.String),
    uploadUrl: Schema.optional(Schema.String),
    headers: Schema.optional(Schema.Record(Schema.String, Schema.String)),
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

const allowedTypesSchema = createSchema(
  Schema.Struct({ allowedTypes: Schema.Array(Schema.String) }),
);

function prepareUpload(image: Blob, field: string) {
  return Effect.tryPromise({
    try: () => postImageForModeration(image, { field }),
    catch: (cause) => new NetworkError({ cause }),
  }).pipe(
    Effect.retry({
      schedule: retrySchedule,
      while: (error) => error._tag === "NetworkError",
    }),
  );
}

export const uploadImageEffect = (image: Blob, field: string) =>
  Effect.gen(function* () {
    let file = image;
    let response = yield* prepareUpload(file, field);
    if (response.status === 415) {
      const allowed = allowedTypesSchema.safeParse(yield* Effect.tryPromise({
        try: () => response.json(),
        catch: () => new UploadFailed(),
      }));
      const type = allowed.success ? allowed.data.allowedTypes.find(isRasterImageType) : undefined;
      if (!type || type === file.type) return yield* Effect.fail(new UploadFailed());

      file = yield* Effect.tryPromise({
        try: () => encodeImage(image, type),
        catch: () => new UploadFailed(),
      });
      response = yield* prepareUpload(file, field);
    }
    if (!response.ok) return yield* Effect.fail(new UploadFailed());
    const raw = yield* Effect.tryPromise({
      try: () => response.json(),
      catch: () => new UploadFailed(),
    });
    const parsed = imageUploadResponseSchema.safeParse(raw);
    if (!parsed.success) return yield* Effect.fail(new UploadFailed());
    if (!parsed.data.approved) return yield* Effect.fail(new ImageRejected());
    const { key, uploadUrl, headers } = parsed.data;
    if (!key?.startsWith("/storage/") || !uploadUrl || !headers)
      return yield* Effect.fail(new UploadFailed());

    const uploaded = yield* Effect.tryPromise({
      try: () => putSignedUpload(uploadUrl, file, headers),
      catch: (cause) => new NetworkError({ cause }),
    }).pipe(
      Effect.retry({
        schedule: retrySchedule,
        while: (error) => error._tag === "NetworkError",
      }),
    );
    if (!uploaded.ok) return yield* Effect.fail(new UploadFailed());
    return key;
  });

export function uploadImage(image: Blob, field = "pfpUrl") {
  return Effect.runPromise(uploadImageEffect(image, field));
}
