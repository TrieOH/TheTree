import { StorageImageError } from "@trieoh/front-core/storage/preprocess-image";
import { StorageModerationError, uploadProfileImageEffect } from "@trieoh/front-core/storage/profile-upload";
import { Data, Effect } from "effect";

export class ImageRejected extends Data.TaggedError("ImageRejected") {}

export const uploadImageEffect = (image: File) =>
  uploadProfileImageEffect(image, "pfpUrl").pipe(
    Effect.mapError((error) =>
      error instanceof StorageModerationError &&
      error.cause instanceof StorageImageError &&
      error.cause.code === "MODERATION_REJECTED"
        ? new ImageRejected()
        : error,
    ),
  );

export function uploadImage(image: File) {
  return Effect.runPromise(uploadImageEffect(image));
}
