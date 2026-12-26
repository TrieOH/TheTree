import assert from "node:assert/strict";
import { env as bindings } from "cloudflare:workers";
import { createCookieBffSession } from "@trieoh/front-core/auth/bff/cookie-session";
import { afterEach, expect, test, vi } from "vitest";
import worker from "../../src/server";

afterEach(() => vi.unstubAllGlobals());

test("only approved platform photos reach S3", async () => {
  let verdict = "unsafe";
  let imageType = "image/webp";
  let projectId: string | null = "project";
  let storageStatus = 200;
  const objects = new Map<string, ArrayBuffer>();
  const defaultPrompt =
    "Does this image contain any explicit, violent, or inappropriate content? Reply with only 'safe' or 'unsafe'.";
  const env: Parameters<typeof worker.fetch>[1] = {
    ...bindings,
    IDENTITYX_API: {
      async fetch(url) {
        assert.equal(new URL(url).pathname, "/auth/introspect");
        return Response.json({ subject: { id: "demo", project_id: projectId } });
      },
    },
    S3_ENDPOINT: "https://storage.example.org",
    S3_BUCKET: "photos",
    S3_ACCESS_KEY_ID: "test",
    S3_SECRET_ACCESS_KEY: "mock",
    STORAGE_IMAGE_MODERATION_MODEL: "@cf/mistralai/mistral-small-3.1-24b-instruct",
    STORAGE_IMAGE_MODERATION_PROMPT: "",
    AI: {
      async run(model, input) {
        assert.equal(model, "@cf/mistralai/mistral-small-3.1-24b-instruct");
        const content = input.messages[0].content;
        assert.equal(content[0].type, "text");
        assert.equal(content[0].text, env.STORAGE_IMAGE_MODERATION_PROMPT || defaultPrompt);
        assert.equal(content[1].type, "image_url");
        const expected = imageType === "image/webp" ? webp : png;
        const bytes = new Uint8Array(await expected.arrayBuffer());
        assert.equal(content[1].image_url.url, `data:${imageType};base64,${btoa(String.fromCharCode(...bytes))}`);
        if (verdict === "offline") throw new Error("Unavailable");
        if (verdict === "invalid") return {};
        return { response: verdict === "safe" ? "safe" : "unsafe" };
      },
    },
  };
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = new Request(input instanceof URL ? input.href : input, init);
    assert.match(request.headers.get("authorization") ?? "", /^AWS4-HMAC-SHA256 /);
    const path = new URL(request.url).pathname;
    if (request.method === "PUT") {
      assert.equal(request.headers.get("content-type"), imageType);
      assert.equal(request.headers.get("cache-control"), "public, max-age=31536000, immutable");
      if (storageStatus === 200) objects.set(path, await request.arrayBuffer());
      return new Response(null, { status: storageStatus });
    }
    assert.equal(request.method, "GET");
    const bytes = objects.get(path);
    return bytes ? new Response(bytes) : new Response(null, { status: 404 });
  });

  const origin = "https://app.example.org";
  const cookieSession = await createCookieBffSession(new Request(origin), {
    name: "identityx-solid-auth",
    password: env.AUTH_SESSION_PASSWORD,
  });
  const expiresAt = new Date(Date.now() + 300_000).toISOString();
  await cookieSession.session.write({
    domain: origin,
    access_token: "mock-access",
    refresh_token: "mock-refresh",
    access_expires_at: expiresAt,
    refresh_expires_at: expiresAt,
  });
  const cookie = cookieSession.applyTo(new Response()).headers.get("Set-Cookie")!.split(";", 1)[0];

  const webp = new Blob(["RIFF1234WEBPVP8 "], { type: "image/webp" });
  const png = new Blob([Uint8Array.of(0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a)], { type: "image/png" });

  const upload = async (includeSession = true, image = webp) => {
    const form = new FormData();
    form.append("path", "other/namespace");
    form.append("idempotencyKey", "client-key");
    form.append("moderationFile", new Blob(["untrusted preview"], { type: "text/plain" }));
    form.append("file", image);
    const request = new Request(origin + "/storage/image/preprocess", {
      method: "POST",
      body: form,
      headers: { Origin: origin, ...(includeSession ? { Cookie: cookie } : {}) },
    });
    request.headers.set(
      "Content-Length",
      String((await request.clone().arrayBuffer()).byteLength),
    );
    return worker.fetch(request, env);
  };

  assert.equal((await upload(false)).status, 401);
  projectId = null;
  env.STORAGE_IMAGE_MAX_SIZE_BYTES = "4";
  assert.equal((await upload()).status, 400);
  env.STORAGE_IMAGE_MAX_SIZE_BYTES = "";
  projectId = "project";
  assert.equal((await upload()).status, 403);
  projectId = null;
  assert.deepEqual(await (await upload()).json(), { approved: false });
  verdict = "invalid";
  assert.deepEqual(await (await upload()).json(), { approved: false });
  verdict = "offline";
  assert.equal((await upload()).status, 500);
  assert.equal(objects.size, 0);

  verdict = "safe";
  env.STORAGE_IMAGE_MODERATION_PROMPT = "Is the image unsafe?";
  storageStatus = 403;
  assert.equal((await upload()).status, 500);
  assert.equal(objects.size, 0);
  storageStatus = 200;

  async function storedUpload(image: Blob) {
    const uploadResponse = await upload(true, image);
    assert.equal(uploadResponse.status, 200);
    const result = await uploadResponse.json<{ key: string }>();
    assert.deepEqual(result, { approved: true, key: result.key });
    const bytes = await image.arrayBuffer();
    const response = await worker.fetch(new Request(origin + "/storage/" + result.key), env);
    assert.equal(response.headers.get("content-type"), image.type);
    assert.deepEqual(new Uint8Array(await response.arrayBuffer()), new Uint8Array(bytes));
    return result.key;
  }

  const key = await storedUpload(webp);
  assert.match(key, /^avatars\/[a-f0-9]{64}\.webp$/);
  const requestSignedUpload = (includeSession = true) =>
    worker.fetch(new Request(origin + "/storage/upload", {
      method: "POST",
      body: JSON.stringify({ filename: key, contentType: webp.type, size: webp.size }),
      headers: {
        "Content-Type": "application/json",
        Origin: origin,
        ...(includeSession ? { Cookie: cookie } : {}),
      },
    }), env);

  assert.equal((await requestSignedUpload(false)).status, 401);
  env.STORAGE_IMAGE_UPLOAD_EXPIRES_SECONDS = "60";
  const signed = await requestSignedUpload();
  assert.equal(signed.status, 200);
  const direct = await signed.json<{ key: string; uploadUrl: string }>();
  assert.match(direct.key, /^uploads\/[a-f0-9-]{36}$/);
  const signedUrl = new URL(direct.uploadUrl);
  assert.equal(signedUrl.pathname, "/photos/" + direct.key);
  assert.equal(signedUrl.searchParams.get("X-Amz-Expires"), "60");
  assert.equal(objects.size, 1);

  assert.equal((await upload(true, png)).status, 400);

  env.STORAGE_IMAGE_ALLOWED_TYPES = "image/png";
  const wrongType = await upload();
  assert.equal(wrongType.status, 400);
  await expect(wrongType.json()).resolves.toEqual({ error: "Only image/png are allowed", allowedTypes: ["image/png"] });
  imageType = "image/png";
  const pngKey = await storedUpload(png);
  assert.match(pngKey, /\.png$/);
  assert.equal((await worker.fetch(new Request(origin + "/storage/" + key), env)).headers.get("content-type"), "image/webp");
});
