import { Schema } from "effect";
import { AwsClient } from "aws4fetch";
import { TRACES_INGEST_PATH } from "@trieoh/front-core/tracing/constants";
import {
  handleTracesIngest,
  type TracesIngestEnv,
} from "@trieoh/front-core/tracing/ingest";
import { BFF_PATH } from "@trieoh/front-core/auth/bff/constants";
import { handleBffRequest, isSameOrigin, openIdentityXSession, type BffEnv } from "./features/auth/api/bff-handler";
import { resolveImageAllowedTypes, resolveImageMaxSize, resolveSignedUploadExpiry } from "@trieoh/front-core/storage/limits";
import { IMAGE_PREPROCESS_PATH } from "@trieoh/front-core/storage/routes";
import { moderateImage, type ImageModerationEnv } from "@trieoh/front-core/storage/moderation";

import { avatarContentType, detectAvatarExtension, supportedAvatarTypes } from "./features/storage/api/avatar-format";

interface StorageEnv extends ImageModerationEnv {
  STORAGE_IMAGE_ALLOWED_TYPES?: string;
  STORAGE_IMAGE_MAX_SIZE_BYTES?: string;
  STORAGE_IMAGE_UPLOAD_EXPIRES_SECONDS?: string;
  ASSETS: { fetch(request: Request): Promise<Response> };
  S3_ENDPOINT: string;
  S3_BUCKET: string;
  S3_ACCESS_KEY_ID: string;
  S3_SECRET_ACCESS_KEY: string;
}

const imageCacheControl = "public, max-age=31536000, immutable";

function storageClient(env: StorageEnv) {
  return new AwsClient({
    accessKeyId: env.S3_ACCESS_KEY_ID,
    secretAccessKey: env.S3_SECRET_ACCESS_KEY,
    service: "s3",
    region: "auto",
    retries: 2,
  });
}

function storageUrl(env: StorageEnv, key: string): URL {
  return new URL(`${env.S3_ENDPOINT.replace(/\/+$/, "")}/${env.S3_BUCKET}/${key}`);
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

async function upload(request: Request, env: StorageEnv & BffEnv) {
  if (!isSameOrigin(request)) return new Response(null, { status: 403 });
  const { bff, cookie } = await openIdentityXSession(request, env, api);
  const session = await bff.introspect();
  if (!session.success) return cookie.applyTo(new Response(null, { status: session.code }));
  const identity = introspectSchema(session.data);
  if (
    identity._tag !== "Some" ||
    !identity.value.subject.id ||
    identity.value.subject.project_id !== null
  )
    return cookie.applyTo(new Response(null, { status: 403 }));

  return cookie.applyTo(await uploadPhoto(request, env));
}

async function uploadPhoto(request: Request, env: StorageEnv) {
  const size = Number(request.headers.get("Content-Length"));
  const limit = resolveImageMaxSize(env.STORAGE_IMAGE_MAX_SIZE_BYTES, 512 * 1024);
  if (!size || size > limit) return new Response(null, { status: 413 });
  const form = await request.formData().catch(() => null);
  const file = form?.get("file");
  if (form?.get("field") !== "pfpUrl" || !(file instanceof File))
    return new Response(null, { status: 400 });
  if (file.size > limit) return new Response(null, { status: 413 });

  const bytes = await file.arrayBuffer();
  const extension = detectAvatarExtension(bytes);
  const type = extension && avatarContentType(extension);
  if (!type || type !== file.type) return new Response(null, { status: 415 });
  const allowedTypes = resolveImageAllowedTypes(env.STORAGE_IMAGE_ALLOWED_TYPES)
    .filter((type) => supportedAvatarTypes.includes(type));
  if (!allowedTypes.includes(type)) return Response.json({ allowedTypes }, { status: 415 });

  let verdict: Awaited<ReturnType<typeof moderateImage>>;
  try {
    verdict = await moderateImage(file, env);
  } catch (error) {
    console.error("[storage/image/preprocess] Moderation unavailable:", error);
    return new Response(null, { status: 503 });
  }
  if (verdict === "unknown") return new Response(null, { status: 503 });
  if (verdict === "unsafe") return Response.json({ approved: false });

  // Bind the PUT to the exact reviewed bytes. The browser only publishes the
  // returned key after the bucket accepts the checksum and completes the PUT.
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", bytes));
  const hash = Array.from(digest, (byte) => byte.toString(16).padStart(2, "0")).join("");
  const key = `avatars/${hash}.${extension}`;
  const headers = {
    "Content-Type": type,
    "Cache-Control": imageCacheControl,
    "x-amz-checksum-sha256": btoa(String.fromCharCode(...digest)),
  };
  const url = storageUrl(env, key);
  url.searchParams.set("X-Amz-Expires", String(resolveSignedUploadExpiry(env.STORAGE_IMAGE_UPLOAD_EXPIRES_SECONDS)));
  const signed = await storageClient(env).sign(url, {
    method: "PUT",
    headers,
    aws: { signQuery: true, allHeaders: true },
  });
  return Response.json(
    { approved: true, uploadUrl: signed.url, key: "/storage/" + key, headers },
    { headers: { "Cache-Control": "private, no-store" } },
  );
}

export default {
  async fetch(request: Request, env: StorageEnv & TracesIngestEnv & BffEnv) {
    const { pathname } = new URL(request.url);
    if (pathname === BFF_PATH) return handleBffRequest(request, env, api);
    if (pathname === TRACES_INGEST_PATH) return handleTracesIngest(request, env);
    if (!pathname.startsWith("/storage/")) return env.ASSETS.fetch(request);
    if (
      !env.S3_ENDPOINT ||
      !env.S3_BUCKET ||
      !env.S3_ACCESS_KEY_ID ||
      !env.S3_SECRET_ACCESS_KEY
    )
      return new Response(null, { status: 503 });
    try {
      if (request.method === "POST" && pathname === IMAGE_PREPROCESS_PATH)
        return await upload(request, env);
      const avatar = /^\/storage\/(avatars\/(?:[a-f0-9-]{36}|[a-f0-9]{64})\.(webp|png|jpg))$/.exec(pathname);
      if (request.method === "GET" && avatar) {
        const image = await storageClient(env).fetch(storageUrl(env, avatar[1]), {
          redirect: "manual",
        });
        if (image.ok)
          return new Response(image.body, {
            headers: {
              "Content-Type": avatarContentType(avatar[2])!,
              "Cache-Control": imageCacheControl,
              "X-Content-Type-Options": "nosniff",
            },
          });
        if (image.status !== 404) return new Response(null, { status: 502 });
      }
      return new Response(null, { status: 404 });
    } catch {
      return new Response(null, { status: 502 });
    }
  },
};
