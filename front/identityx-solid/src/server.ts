import { Data, Effect, Schema } from "effect";
import { AwsClient } from "aws4fetch";

interface StorageEnv {
  ASSETS: { fetch(request: Request): Promise<Response> };
  S3_ENDPOINT: string;
  S3_BUCKET: string;
  S3_ACCESS_KEY_ID: string;
  S3_SECRET_ACCESS_KEY: string;
  STORAGE_IMAGE_MODERATION_MODEL: string;
  STORAGE_IMAGE_MODERATION_PROMPT: string;
  AI: {
    run(
      model: string,
      input: {
        messages: {
          role: "user";
          content: (
            | { type: "text"; text: string }
            | { type: "image_url"; image_url: { url: string } }
          )[];
        }[];
        max_tokens: number;
        temperature: number;
      },
    ): Promise<{ response?: string }>;
  };
}

const imageHeaders = {
  "Content-Type": "image/webp",
  "Cache-Control": "public, max-age=31536000, immutable",
};

function storage(env: StorageEnv, key: string, body?: ArrayBuffer) {
  const client = new AwsClient({
    accessKeyId: env.S3_ACCESS_KEY_ID,
    secretAccessKey: env.S3_SECRET_ACCESS_KEY,
    service: "s3",
    region: "auto",
    retries: 2,
  });
  const endpoint = env.S3_ENDPOINT.replace(/\/+$/, "");
  return client.fetch(`${endpoint}/${env.S3_BUCKET}/${key}`, {
    method: body ? "PUT" : "GET",
    redirect: "manual",
    headers: body ? imageHeaders : undefined,
    body,
  });
}

const api =
  import.meta.env.VITE_API_URL ||
  (import.meta.env.DEV
    ? "http://localhost:8080"
    : "https://api.identityx.trieoh.com");

const introspectSchema = Schema.decodeUnknownOption(
  Schema.Struct({
    subject: Schema.Struct({
      id: Schema.String,
      project_id: Schema.NullOr(Schema.String),
    }),
  }),
);

async function upload(request: Request, env: StorageEnv) {
  const authorization = request.headers.get("Authorization");
  if (!authorization?.startsWith("Bearer "))
    return new Response(null, { status: 401 });
  const session = await fetch(new URL("/auth/introspect", api), {
    headers: { authorization },
    redirect: "manual",
  });
  if (!session.ok) return new Response(null, { status: 401 });
  const identity = introspectSchema(await session.json());
  if (
    identity._tag !== "Some" ||
    !identity.value.subject.id ||
    identity.value.subject.project_id !== null
  )
    return new Response(null, { status: 403 });

  // A 256px WebP thumbnail plus multipart framing.
  const size = Number(request.headers.get("Content-Length"));
  if (!size || size > 512 * 1024) return new Response(null, { status: 413 });
  const form = await request.formData().catch(() => null);
  const file = form?.get("file");
  if (
    form?.get("field") !== "pfpUrl" ||
    !(file instanceof File) ||
    file.type !== "image/webp"
  )
    return new Response(null, { status: 400 });
  const bytes = await file.arrayBuffer();
  const signature = new TextDecoder().decode(bytes.slice(0, 16));
  if (
    !signature.startsWith("RIFF") ||
    !signature.slice(8).startsWith("WEBPVP8")
  )
    return new Response(null, { status: 415 });
  return Effect.runPromise(
    storePhoto(bytes, env).pipe(
      Effect.catchTags({
        ModerationUnavailable: ({ cause }) => {
          console.error("[storage/image/preprocess] Moderation unavailable:", cause);
          return Effect.succeed(new Response(null, { status: 503 }));
        },
        StorageUnavailable: ({ cause }) => {
          console.error("[storage/image/preprocess] Storage unavailable:", cause);
          return Effect.succeed(new Response(null, { status: 502 }));
        },
      }),
    ),
  );
}

class ModerationUnavailable extends Data.TaggedError("ModerationUnavailable")<{
  cause: unknown;
}> {}
class StorageUnavailable extends Data.TaggedError("StorageUnavailable")<{
  cause: unknown;
}> {}

function toBase64(bytes: ArrayBuffer): string {
  const view = new Uint8Array(bytes);
  let binary = "";
  for (let i = 0; i < view.length; i += 0x8000) {
    binary += String.fromCharCode(...view.subarray(i, i + 0x8000));
  }
  return btoa(binary);
}

function storePhoto(bytes: ArrayBuffer, env: StorageEnv) {
  return Effect.gen(function* () {
    const moderation = yield* Effect.tryPromise({
      try: () =>
        env.AI.run(env.STORAGE_IMAGE_MODERATION_MODEL, {
          messages: [
            {
              role: "user",
              content: [
                { type: "text", text: env.STORAGE_IMAGE_MODERATION_PROMPT },
                {
                  type: "image_url",
                  image_url: {
                    url: `data:image/webp;base64,${toBase64(bytes)}`,
                  },
                },
              ],
            },
          ],
          max_tokens: 5,
          temperature: 0.0,
        }),
      catch: (cause) => new ModerationUnavailable({ cause }),
    });
    const verdict = String(moderation.response ?? "")
      .trim()
      .toLowerCase();
    if (!verdict.startsWith("safe") && !verdict.startsWith("unsafe"))
      return yield* Effect.fail(
        new ModerationUnavailable({ cause: `Invalid moderation response: ${verdict}` }),
      );
    if (!verdict.startsWith("safe")) return Response.json({ approved: false });

    const key = yield* Effect.tryPromise({
      try: async () => {
        // A retry after a lost response writes the same object.
        const digest = await crypto.subtle.digest("SHA-256", bytes);
        const hash = Array.from(new Uint8Array(digest), (b) =>
          b.toString(16).padStart(2, "0"),
        ).join("");
        const key = `avatars/${hash}.webp`;
        const uploaded = await storage(env, key, bytes);
        if (!uploaded.ok) {
          const detail = await uploaded.text().catch(() => "");
          throw new Error(
            `Could not store photo (${uploaded.status})${detail ? `: ${detail}` : ""}`,
          );
        }
        return key;
      },
      catch: (cause) => new StorageUnavailable({ cause }),
    });
    return Response.json({ approved: true, key: "/storage/" + key });
  });
}

export default {
  async fetch(request: Request, env: StorageEnv) {
    const { pathname } = new URL(request.url);
    if (!pathname.startsWith("/storage/")) return env.ASSETS.fetch(request);
    if (
      !env.S3_ENDPOINT ||
      !env.S3_BUCKET ||
      !env.S3_ACCESS_KEY_ID ||
      !env.S3_SECRET_ACCESS_KEY
    )
      return new Response(null, { status: 503 });
    try {
      if (request.method === "POST" && pathname === "/storage/image/preprocess")
        return await upload(request, env);
      if (
        request.method === "GET" &&
        /^\/storage\/avatars\/(?:[a-f0-9-]{36}|[a-f0-9]{64})\.webp$/.test(
          pathname,
        )
      ) {
        const image = await storage(env, pathname.slice("/storage/".length));
        if (image.ok)
          return new Response(image.body, {
            headers: { ...imageHeaders, "X-Content-Type-Options": "nosniff" },
          });
        if (image.status !== 404) return new Response(null, { status: 502 });
      }
      return new Response(null, { status: 404 });
    } catch {
      return new Response(null, { status: 502 });
    }
  },
};
