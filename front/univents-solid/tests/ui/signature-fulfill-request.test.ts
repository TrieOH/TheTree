import { Effect } from "effect";
import { afterEach, expect, it, vi } from "vitest";
import { fulfillSignatureRequestEffect } from "@/features/signatures/api/mutations";

vi.mock("@trieoh/front-core/storage/preprocess-image", () => ({
  convertToWebP: async (file: File) => new File([file], "ada.webp", { type: "image/webp" }),
}));

afterEach(() => {
  vi.unstubAllGlobals();
});

const image = new File(["ink"], "ada.png", { type: "image/png" });

it("sends the link and the image to our Worker in one request", async () => {
  const fetch = vi.fn(async (_url: string, _init: RequestInit) =>
    Response.json({ id: "signature-1" }, { status: 201 }));
  vi.stubGlobal("fetch", fetch);

  const signature = await Effect.runPromise(fulfillSignatureRequestEffect("link-token", image));

  expect(signature.id).toBe("signature-1");
  expect(fetch).toHaveBeenCalledOnce();
  const [url, init] = fetch.mock.calls[0];
  expect(url).toBe("/api/signature-requests/fulfill");
  const form = init.body as FormData;
  expect(form.get("token")).toBe("link-token");
  expect((form.get("file") as File).type).toBe("image/webp");
});

it("tells the guest why the link was refused", async () => {
  vi.stubGlobal("fetch", async () =>
    Response.json({ error: "Este link já foi usado." }, { status: 409 }));
  await expect(Effect.runPromise(fulfillSignatureRequestEffect("link-token", image)))
    .rejects.toThrow("Este link já foi usado.");
});
