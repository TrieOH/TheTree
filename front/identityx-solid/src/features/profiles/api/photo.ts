import { defaultTokenStore } from "@trieoh/identityx-sdk-ts";
import { Data, Effect, Schedule } from "effect";

export class PhotoRejected extends Data.TaggedError("PhotoRejected") {}
class UploadFailed extends Data.TaggedError("UploadFailed") {}
class NetworkError extends Data.TaggedError("NetworkError")<{
  cause: unknown;
}> {}

const retrySchedule = Schedule.exponential("150 millis").pipe(
  Schedule.jittered,
  Schedule.upTo({ times: 2 }),
);

export const uploadPhotoEffect = (photo: Blob) =>
  Effect.gen(function* () {
    const token = defaultTokenStore.getAccessToken();
    if (!token) return yield* Effect.fail(new UploadFailed());
    const body = new FormData();
    body.append("field", "pfpUrl");
    body.append("file", photo, "avatar.webp");

    const response = yield* Effect.tryPromise({
      try: (signal) =>
        fetch("/storage/image/preprocess", {
          method: "POST",
          headers: { Authorization: "Bearer " + token },
          body,
          signal,
        }),
      catch: (cause) => new NetworkError({ cause }),
    }).pipe(Effect.retry(retrySchedule));

    if (!response.ok) return yield* Effect.fail(new UploadFailed());
    const result = yield* Effect.tryPromise({
      try: () =>
        response.json() as Promise<{
          approved?: boolean;
          key?: unknown;
        } | null>,
      catch: () => new UploadFailed(),
    });
    if (result?.approved === false)
      return yield* Effect.fail(new PhotoRejected());
    if (
      result?.approved !== true ||
      typeof result.key !== "string" ||
      !result.key.startsWith("/storage/avatars/")
    )
      return yield* Effect.fail(new UploadFailed());
    return result.key;
  });

export function uploadPhoto(photo: Blob) {
  return Effect.runPromise(uploadPhotoEffect(photo));
}
