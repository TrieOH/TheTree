import assert from "node:assert/strict";
import { test } from "node:test";
import worker from "../dist/identityx_solid/index.js";

test("only approved platform photos reach S3", async (t) => {
  let verdict = "unsafe";
  let projectId = "project";
  const objects = new Map();
  const env = {
    S3_ENDPOINT: "https://storage.example.org",
    S3_BUCKET: "photos",
    S3_ACCESS_KEY_ID: "test",
    S3_SECRET_ACCESS_KEY: "mock",
    AI: {
      async run() {
        if (verdict === "offline") throw new Error("Unavailable");
        return { description: verdict };
      },
    },
  };
  t.mock.method(globalThis, "fetch", async (input, init) => {
    const request = new Request(input, init);
    if (new URL(request.url).pathname === "/auth/introspect") {
      return Response.json({ subject: { id: "demo", project_id: projectId } });
    }
    assert.match(request.headers.get("authorization"), /^AWS4-HMAC-SHA256 /);
    if (request.method === "PUT") {
      objects.set(request.url, await request.arrayBuffer());
      return new Response(null);
    }
    return new Response(objects.get(request.url));
  });

  const origin = "https://app.example.org";
  const upload = async () => {
    const form = new FormData();
    form.append("field", "pfpUrl");
    form.append(
      "file",
      new Blob(["RIFF1234WEBPVP8 "], { type: "image/webp" }),
      "avatar.webp",
    );
    const request = new Request(origin + "/storage/image/preprocess", {
      method: "POST",
      body: form,
      headers: { Authorization: "Bearer mock" },
    });
    request.headers.set(
      "Content-Length",
      String((await request.clone().arrayBuffer()).byteLength),
    );
    return worker.fetch(request, env);
  };

  assert.equal((await upload()).status, 403);
  projectId = null;
  assert.deepEqual(await (await upload()).json(), { approved: false });
  verdict = "offline";
  assert.equal((await upload()).status, 503);
  assert.equal(objects.size, 0);

  verdict = "safe";
  const { key, approved } = await (await upload()).json();
  assert.equal(approved, true);
  assert.match(key, /^\/storage\/avatars\/[a-f0-9]{64}\.webp$/);
  assert.equal((await (await upload()).json()).key, key);
  assert.equal(objects.size, 1);
  const response = await worker.fetch(new Request(origin + key), env);
  assert.equal(response.headers.get("content-type"), "image/webp");
  assert.equal(await response.text(), "RIFF1234WEBPVP8 ");
});
