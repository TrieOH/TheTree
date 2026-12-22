import { putSignedUpload } from "./browser";
import { convertToWebP } from "./preprocess-image";
import { SIGNED_UPLOAD_PATH } from "./routes";
import type { StorageUploadRequest, StorageUploadResponse } from "./types";
import { withSpan } from "../tracing/browser";

export const uploadFile = async (file: File, path?: string): Promise<string> =>
  withSpan("action:file-upload", async () => {
    const image = await convertToWebP(file);
    const filename = path
      ? `${path}/${Date.now()}-${image.name}`
      : `${Date.now()}-${image.name}`;

    const uploadPayload: StorageUploadRequest = {
      filename,
      contentType: image.type,
      size: image.size,
    };

    const uploadRes = await fetch(SIGNED_UPLOAD_PATH, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(uploadPayload),
    });

    if (!uploadRes.ok) {
      const errorData: { error?: string } = await uploadRes.json();
      throw new Error(errorData.error ?? "Failed to get upload URL");
    }
    const { uploadUrl, key }: StorageUploadResponse =
      await uploadRes.json();

    if (!key) throw new Error("Storage response is missing the object key");

    const putRes = await putSignedUpload(uploadUrl, image, { "Content-Type": image.type });

    if (!putRes.ok) throw new Error("Failed to upload file");

    return key;
  });
