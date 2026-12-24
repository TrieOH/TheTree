import { afterEach, expect, it, vi } from "vitest";
import { isAvatarInputFile } from "@/features/storage/lib/thumbnail";
import { uploadImage } from "@/features/storage/api/upload-image";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("converts the avatar to the configured format and publishes its key after PUT", async () => {
  vi.stubGlobal("createImageBitmap", async () => ({ width: 64, height: 64, close() {} }));
  vi.spyOn(HTMLCanvasElement.prototype, "getContext")
    .mockReturnValue({ drawImage() {} } as unknown as CanvasRenderingContext2D);
  vi.spyOn(HTMLCanvasElement.prototype, "toBlob")
    .mockImplementation((callback, type) => callback(new Blob(["png"], { type })));

  const key = "/storage/avatars/photo.png";
  const uploadUrl = "https://bucket.example/photos/photo.png?X-Amz-Signature=test";
  const fetch = vi.fn(async (_url: string, _init: RequestInit) => new Response())
    .mockResolvedValueOnce(Response.json({ allowedTypes: ["image/png"] }, { status: 415 }))
    .mockResolvedValueOnce(Response.json({
      approved: true,
      key,
      uploadUrl,
      headers: { "Content-Type": "image/png", "x-amz-checksum-sha256": "digest" },
    }));
  vi.stubGlobal("fetch", fetch);

  await expect(uploadImage(new Blob(["webp"], { type: "image/webp" }))).resolves.toBe(key);
  const [, preprocess] = fetch.mock.calls[1];
  expect(((preprocess.body as FormData).get("file") as File).type).toBe("image/png");
  const [url, put] = fetch.mock.calls[2];
  expect(url).toBe(uploadUrl);
  expect(put).toMatchObject({
    method: "PUT",
    credentials: "omit",
    headers: { "Content-Type": "image/png", "x-amz-checksum-sha256": "digest" },
  });
  expect((put.body as Blob).type).toBe("image/png");
});


it("accepts a 10 MiB source avatar before resizing and rejects larger files", () => {
  const file = new File(["photo"], "avatar.jpg", { type: "image/jpeg" });
  const maxSourceBytes = 10 * 1024 * 1024;
  Object.defineProperty(file, "size", { value: maxSourceBytes, configurable: true });
  expect(isAvatarInputFile(file)).toBe(true);
  Object.defineProperty(file, "size", { value: maxSourceBytes + 1 });
  expect(isAvatarInputFile(file)).toBe(false);
});
