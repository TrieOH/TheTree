import { imageReference, resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { afterEach, expect, it, vi } from "vitest";
import { isAvatarInputFile } from "@/features/storage/lib/thumbnail";
import { uploadImage } from "@/features/storage/api/upload-image";

afterEach(() => {
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it.each([
  [1920, 1080, 256, 144],
  [1080, 1920, 144, 256],
  [120, 80, 120, 80],
])("resizes the entire %dx%d avatar without cropping or enlarging", async (width, height, w, h) => {
  const bitmap = { width, height, close() {} };
  const drawImage = vi.fn();
  vi.stubGlobal("createImageBitmap", async () => bitmap);
  vi.spyOn(HTMLCanvasElement.prototype, "getContext")
    .mockReturnValue({ drawImage } as unknown as CanvasRenderingContext2D);
  vi.spyOn(HTMLCanvasElement.prototype, "toBlob")
    .mockImplementation((callback, type) => callback(new Blob(["webp"], { type })));
  vi.stubGlobal("fetch", async () => Response.json({ approved: true, key: "avatars/photo.webp" }));

  await uploadImage(new File(["photo"], "photo.jpg", { type: "image/jpeg" }));
  expect(drawImage).toHaveBeenCalledWith(bitmap, 0, 0, w, h);
});

it("converts the avatar to the configured format and returns an API-compatible storage reference", async () => {
  vi.stubGlobal("createImageBitmap", async () => ({ width: 64, height: 64, close() {} }));
  vi.spyOn(HTMLCanvasElement.prototype, "getContext")
    .mockReturnValue({ drawImage() {} } as unknown as CanvasRenderingContext2D);
  vi.spyOn(HTMLCanvasElement.prototype, "toBlob")
    .mockImplementation((callback, type) => callback(new Blob(["png"], { type })));

  const key = "avatars/photo.png";
  const fetch = vi.fn(async (_url: string, _init: RequestInit) => new Response())
    .mockResolvedValueOnce(Response.json({ allowedTypes: ["image/png"] }, { status: 400 }))
    .mockResolvedValueOnce(Response.json({ approved: true, key }));
  vi.stubGlobal("fetch", fetch);

  await expect(uploadImage(new File(["webp"], "avatar.webp", { type: "image/webp" }))).resolves.toBe(key);
  const [, preprocess] = fetch.mock.calls[1];
  expect(((preprocess.body as FormData).get("file") as File).type).toBe("image/png");
  expect(fetch).toHaveBeenCalledTimes(2);
  expect(preprocess.method).toBe("POST");
});


it("accepts a 10 MiB source avatar before resizing and rejects larger files", () => {
  const file = new File(["photo"], "avatar.jpg", { type: "image/jpeg" });
  const maxSourceBytes = 10 * 1024 * 1024;
  Object.defineProperty(file, "size", { value: maxSourceBytes, configurable: true });
  expect(isAvatarInputFile(file)).toBe(true);
  Object.defineProperty(file, "size", { value: maxSourceBytes + 1 });
  expect(isAvatarInputFile(file)).toBe(false);
});

it("resolves the bucket key with or without a media origin", () => {
  const key = "avatars/photo.webp";
  vi.stubEnv("VITE_STORAGE_URL", "https://media.identityx.com.br/");
  expect(resolveStorageUrl(key)).toBe("https://media.identityx.com.br/avatars/photo.webp");
  vi.stubEnv("VITE_STORAGE_URL", "");
  expect(resolveStorageUrl(key)).toBe("/avatars/photo.webp");
});

it.each(["https://example.org/avatar.png", "avatars/photo.webp", "", null, undefined])(
  "preserves existing image references and removal values (%s)",
  (value) => expect(imageReference(value)).toBe(value),
);
