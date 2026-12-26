import { StorageImageError } from "@trieoh/front-core/storage/preprocess-image";
import { StorageModerationError, uploadProfileImageEffect } from "@trieoh/front-core/storage/profile-upload";
import { Data, Effect } from "effect";

export class ImageRejected extends Data.TaggedError("ImageRejected") {}

export const uploadImageEffect = (image: Blob) =>
  uploadProfileImageEffect(new File([image], "avatar.webp", { type: image.type }), "pfpUrl").pipe(
    Effect.map((key) => `/storage/${key}`),
    Effect.mapError((error) =>
      error instanceof StorageModerationError &&
      error.cause instanceof StorageImageError &&
      error.cause.code === "MODERATION_REJECTED"
        ? new ImageRejected()
        : error,
    ),
  );

export function uploadImage(image: Blob) {
  return Effect.runPromise(uploadImageEffect(image));
}
