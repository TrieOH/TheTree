import { uploadProfileImage } from "@/features/storage/api";
import { afterEach, describe, expect, it, vi } from "vitest";
import { preprocessImageUpload, uploadFile } from "../../src/features/storage/api/index";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function mockWebPEncoder() {
  vi.stubGlobal("createImageBitmap", vi.fn(async () => ({
    width: 64,
    height: 64,
    close() {},
  })));
  vi.spyOn(HTMLCanvasElement.prototype, "getContext")
    .mockImplementation(() => ({ drawImage() {} }) as unknown as CanvasRenderingContext2D);
  vi.spyOn(HTMLCanvasElement.prototype, "toBlob").mockImplementation((callback, type) => {
    callback(new Blob(["webp"], { type }));
  });
}

describe("storage object references", () => {
  it("keeps the profile setup directory and normalizes the returned key", async () => {
    mockWebPEncoder();
    const fetchSpy = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      Response.json({ approved: true, key: "/profiles/images/avatar.webp" }),
    );
    const file = new File(["image"], "photo.png", { type: "image/png" });
    const key = await uploadProfileImage(file, "pfpUrl", {
      path: "profiles/images",
    });
    expect(key).toBe("profiles/images/avatar.webp");
    const form = fetchSpy.mock.calls[0][1]?.body as FormData;
    expect(form.get("path")).toBe("profiles/images");
    expect(form.get("idempotencyKey")).toBeTruthy();
    expect((form.get("file") as File).type).toBe("image/webp");
  });

  it("converts PNG before requesting a signed WebP upload and returns the key", async () => {
    mockWebPEncoder();
    const fetchSpy = vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(new Response(JSON.stringify({
        uploadUrl: "https://s3.test/bucket/signatures/image.webp?signature=abc",
        key: "signatures/image.webp",
      }), { status: 200 }))
      .mockResolvedValueOnce(new Response(null, { status: 200 }));

    const key = await uploadFile(new File(["image"], "image.png", { type: "image/png" }), "signatures");
    expect(key).toBe("signatures/image.webp");
    const payload = JSON.parse(String(fetchSpy.mock.calls[0][1]?.body));
    expect(payload).toMatchObject({ contentType: "image/webp", size: 4 });
    expect(payload.filename).toMatch(/\.webp$/);
    expect(fetchSpy).toHaveBeenLastCalledWith(
      "https://s3.test/bucket/signatures/image.webp?signature=abc",
      expect.objectContaining({ method: "PUT", headers: { "Content-Type": "image/webp" } }),
    );
  });

  it("rejects a signed-upload response without a key before sending the file", async () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response(JSON.stringify({
      uploadUrl: "https://s3.test/upload",
      publicUrl: "https://cdn.test/image.png",
    }), { status: 200 }));
    await expect(uploadFile(new File(["image"], "image.webp", { type: "image/webp" })))
      .rejects.toThrow("missing the object key");
    expect(fetchSpy).toHaveBeenCalledOnce();
  });

  it("sends a WebP image for moderation and returns its key", async () => {
    mockWebPEncoder();
    const fetchSpy = vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response(JSON.stringify({
      approved: true,
      key: "profiles/images/avatar.webp",
    }), { status: 200 }));
    expect(await preprocessImageUpload(new File(["image"], "image.png", { type: "image/png" })))
      .toBe("profiles/images/avatar.webp");
    const form = fetchSpy.mock.calls[0][1]?.body as FormData;
    expect((form.get("file") as File).type).toBe("image/webp");
  });
});
