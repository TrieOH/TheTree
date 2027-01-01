import { AwsClient } from "aws4fetch";
import { Data, Effect } from "effect";
import { resolveImageAllowedTypes, resolveImageMaxSize, resolveSignedUploadExpiry } from "./limits";
import { moderateImage, type ImageModerationEnv } from "./moderation";
import { IMAGE_PREPROCESS_PATH, SIGNED_UPLOAD_PATH } from "./routes";
import type { StorageUploadRequest } from "./types";

export interface StorageRuntimeEnv extends ImageModerationEnv {
  S3_ENDPOINT: string;
  S3_BUCKET: string;
  S3_ACCESS_KEY_ID: string;
  S3_SECRET_ACCESS_KEY: string;
  STORAGE_IMAGE_ALLOWED_TYPES?: string;
  STORAGE_IMAGE_MAX_SIZE_BYTES?: string;
  STORAGE_IMAGE_UPLOAD_EXPIRES_SECONDS?: string;
}

function privateJsonResponse(data: unknown, init?: ResponseInit) {
  const headers = new Headers(init?.headers);
  headers.set("Cache-Control", "private, no-store");
  return Response.json(data, { ...init, headers });
}

const DEFAULT_MAX_SIZE_BYTES = 10 * 1024 * 1024; // 10MB
export class StorageValidationError extends Data.TaggedError(
  "StorageValidationError",
)<{
  readonly message: string;
  readonly allowedTypes?: readonly string[];
}> { }

export class StorageConfigError extends Data.TaggedError("StorageConfigError")<{
  readonly message: string;
}> { }

export class StorageUploadError extends Data.TaggedError("StorageUploadError")<{
  readonly message: string;
  readonly cause?: unknown;
}> { }

export function getStorageConfig(env: StorageRuntimeEnv) {
  const endpoint = (env.S3_ENDPOINT ?? "").trim();
  const bucket = (env.S3_BUCKET ?? "").trim();
  const accessKeyId = (env.S3_ACCESS_KEY_ID ?? "").trim();
  const secretAccessKey = (env.S3_SECRET_ACCESS_KEY ?? "").trim();

  return {
    endpoint,
    bucket,
    accessKeyId,
    secretAccessKey,
  };
}

function getS3Url(key: string, env: StorageRuntimeEnv): URL {
  const config = getStorageConfig(env);
  if (!config.endpoint || !/^https?:\/\//.test(config.endpoint))
    throw new Error("Invalid or missing S3_ENDPOINT protocol (http/https)");

  const baseUrl = config.endpoint.replace(/\/+$/, "");
  const cleanKey = key.replace(/^\/+/, "");
  return new URL(`${baseUrl}/${config.bucket}/${cleanKey}`);
}

function getMaxSize(env: StorageRuntimeEnv) {
  return resolveImageMaxSize(env.STORAGE_IMAGE_MAX_SIZE_BYTES, DEFAULT_MAX_SIZE_BYTES);
}

function buildAllowedTypesErrorMessage(types: readonly string[]) {
  return `Only ${types.join(", ")} are allowed`;
}

/**
 * Validates that all required S3 environment variables are present
 */
export const validateEnvEffect = (
  env: StorageRuntimeEnv,
): Effect.Effect<void, StorageConfigError> =>
  Effect.gen(function* () {
    const keys: (keyof StorageRuntimeEnv)[] = [
      "S3_ENDPOINT",
      "S3_BUCKET",
      "S3_ACCESS_KEY_ID",
      "S3_SECRET_ACCESS_KEY",
    ];
    for (const key of keys) {
      if (!env[key]) {
        yield* Effect.fail(
          new StorageConfigError({
            message: `Missing environment variable: ${key}`,
          }),
        );
      }
    }
  });

const getAwsClient = (env: StorageRuntimeEnv) => {
  const config = getStorageConfig(env);
  return new AwsClient({
    accessKeyId: config.accessKeyId,
    secretAccessKey: config.secretAccessKey,
    service: "s3",
    region: "auto",
  });
};

/** Keeps only plain folder names: dots or escapes could lead out of the bucket. */
function sanitizePath(path: string) {
  return path
    .split("/")
    .map((folder) => folder.replace(/[^\w-]/g, ""))
    .filter(Boolean)
    .join("/");
}

function inFolder(path: string, name: string) {
  const folder = sanitizePath(path);
  return folder ? `${folder}/${name}` : name;
}

/** A signed write replaces whatever is at its key, so the key is always new. */
function signedUploadKey({ filename }: StorageUploadRequest) {
  const slash = filename.lastIndexOf("/");
  const name = filename.slice(slash + 1).replace(/\s+/g, "-").replace(/[^\w.-]/g, "");
  return inFolder(filename.slice(0, slash + 1), `${crypto.randomUUID()}-${name}`);
}

/**
 * The hash of the bytes is in the key: a retry lands on the same object, and a
 * different image never replaces one already stored.
 */
async function moderatedUploadKey(file: File, path: string, idempotencyKey: string) {
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", await file.arrayBuffer()));
  const hash = Array.from(digest, (byte) => byte.toString(16).padStart(2, "0")).join("");
  const id = idempotencyKey.replace(/[^\w-]/g, "") || crypto.randomUUID();
  const extension = file.type.replace(/^image\//, "").replace(/\W/g, "");
  return inFolder(path, `${id}-${hash}.${extension}`);
}

export const moderateFileBytesEffect = (
  file: File,
  env: StorageRuntimeEnv,
): Effect.Effect<boolean, StorageUploadError> =>
  Effect.tryPromise({
    try: async () => (await moderateImage(file, env)) === "safe",
    catch: (cause) =>
      new StorageUploadError({
        message:
          cause instanceof Error ? cause.message : "Falha na moderação de imagem",
        cause,
      }),
  });

export const putFileToStorageEffect = (
  file: File,
  key: string,
  env: StorageRuntimeEnv,
): Effect.Effect<string, StorageUploadError> =>
  Effect.tryPromise({
    try: async () => {
      const aws = getAwsClient(env);
      const uploadUrl = getS3Url(key, env);
      const res = await aws.fetch(uploadUrl.toString(), {
        method: "PUT",
        body: file,
        headers: {
          "Content-Type": file.type,
          "Cache-Control": "public, max-age=31536000, immutable",
        },
      });

      if (!res.ok) {
        const responseBody = await res.text().catch(() => "");
        const storageMessage = responseBody.match(
          /<Message>(.*?)<\/Message>/s,
        )?.[1];
        throw new Error(
          `Falha ao enviar imagem para o storage (${res.status})${storageMessage ? `: ${storageMessage}` : ""
          }`,
        );
      }

      return key.replace(/^\/+/, "");
    },
    catch: (cause) =>
      new StorageUploadError({
        message: cause instanceof Error ? cause.message : "Falha ao enviar imagem",
        cause,
      }),
  });

export const deleteFromStorageEffect = (
  key: string,
  env: StorageRuntimeEnv,
): Effect.Effect<void, StorageUploadError> =>
  Effect.tryPromise({
    try: async () => {
      const res = await getAwsClient(env).fetch(getS3Url(key, env).toString(), { method: "DELETE" });
      if (!res.ok) throw new Error(`Falha ao apagar imagem do storage (${res.status})`);
    },
    catch: (cause) =>
      new StorageUploadError({
        message: cause instanceof Error ? cause.message : "Falha ao apagar imagem",
        cause,
      }),
  });

export const validateImageEffect = (
  file: File,
  env: StorageRuntimeEnv,
): Effect.Effect<void, StorageValidationError> => {
  const allowedTypes = resolveImageAllowedTypes(env.STORAGE_IMAGE_ALLOWED_TYPES);
  if (!allowedTypes.includes(file.type))
    return Effect.fail(
      new StorageValidationError({ message: buildAllowedTypesErrorMessage(allowedTypes), allowedTypes }),
    );
  const maxSize = getMaxSize(env);
  if (file.size > maxSize)
    return Effect.fail(
      new StorageValidationError({ message: `File exceeds ${maxSize} byte limit` }),
    );
  return Effect.void;
};

const readImageFormDataEffect = (
  request: Request,
): Effect.Effect<
  {
    file: File;
    moderationFile: File;
    path: string;
    idempotencyKey: string;
  },
  StorageValidationError
> =>
  Effect.tryPromise({
    try: async () => {
      const formData = await request.formData();
      const file = formData.get("file");
      const moderationFile = formData.get("moderationFile");
      const path = formData.get("path");
      const idempotencyKey = formData.get("idempotencyKey");

      if (!(file instanceof File)) throw new Error("Missing file");

      return {
        file,
        moderationFile: moderationFile instanceof File ? moderationFile : file,
        path: typeof path === "string" ? path : "",
        idempotencyKey: typeof idempotencyKey === "string" ? idempotencyKey : "",
      };
    },
    catch: (cause) =>
      new StorageValidationError({
        message: cause instanceof Error ? cause.message : "Missing file",
      }),
  });

export const handleStorageUploadEffect = (
  request: Request,
  env: StorageRuntimeEnv,
  keyFromUpload: (upload: StorageUploadRequest) => string = signedUploadKey,
): Effect.Effect<Response, never> =>
  Effect.gen(function* () {
    yield* validateEnvEffect(env);

    const upload = yield* Effect.tryPromise({
      try: () => request.json() as Promise<StorageUploadRequest>,
      catch: () =>
        new StorageValidationError({
          message: "Invalid JSON payload",
        }),
    });

    const { contentType, size } = upload;
    const allowedTypes = resolveImageAllowedTypes(env.STORAGE_IMAGE_ALLOWED_TYPES);
    const maxSize = getMaxSize(env);

    if (!allowedTypes.includes(contentType)) {
      yield* Effect.fail(
        new StorageValidationError({
          message: buildAllowedTypesErrorMessage(allowedTypes),
        }),
      );
    }

    if (size > maxSize) {
      yield* Effect.fail(
        new StorageValidationError({
          message: `File exceeds ${maxSize} byte limit`,
        }),
      );
    }

    const aws = getAwsClient(env);
    const key = keyFromUpload(upload).replace(/^\/+/, "");
    const uploadUrl = getS3Url(key, env);
    uploadUrl.searchParams.set(
      "X-Amz-Expires",
      String(resolveSignedUploadExpiry(env.STORAGE_IMAGE_UPLOAD_EXPIRES_SECONDS)),
    );

    const signed = yield* Effect.tryPromise({
      try: () =>
        aws.sign(
          new Request(uploadUrl, {
            method: "PUT",
            headers: { "Content-Type": contentType },
          }),
          { aws: { signQuery: true } },
        ),
      catch: (cause) =>
        new StorageUploadError({
          message: "Upload failed",
          cause,
        }),
    });

    return privateJsonResponse({
      uploadUrl: signed.url,
      key,
    });
  }).pipe(
    Effect.catchTags({
      StorageValidationError: (err) =>
        Effect.succeed(
          privateJsonResponse({ error: err.message }, { status: 400 }),
        ),
      StorageConfigError: (err) =>
        Effect.succeed(
          privateJsonResponse({ error: err.message }, { status: 500 }),
        ),
      StorageUploadError: (err) =>
        Effect.succeed(
          privateJsonResponse({ error: err.message }, { status: 500 }),
        ),
    }),
    Effect.catch((err: unknown) =>
      Effect.succeed(
        privateJsonResponse(
          { error: err instanceof Error ? err.message : "Upload failed" },
          { status: 500 },
        ),
      ),
    ),
  );

export async function handleStorageUpload(
  request: Request,
  env: StorageRuntimeEnv,
  keyFromUpload: (upload: StorageUploadRequest) => string = signedUploadKey,
): Promise<Response> {
  return Effect.runPromise(handleStorageUploadEffect(request, env, keyFromUpload));
}

interface ModeratedUploadOptions {
  /** Derive a trusted key for uploads that must stay in a server-owned namespace. */
  keyFromFile?: (file: File) => Promise<string>;
  /** Require the model to review the same bytes that will be stored. */
  moderateStoredFile?: boolean;
}

export const handleStorageImagePreprocessEffect = (
  request: Request,
  env: StorageRuntimeEnv,
  options: ModeratedUploadOptions = {},
): Effect.Effect<Response, never> =>
  Effect.gen(function* () {
    yield* validateEnvEffect(env);

    const { file, moderationFile: preview, path, idempotencyKey } =
      yield* readImageFormDataEffect(request);

    const moderationFile = options.moderateStoredFile ? file : preview;
    yield* validateImageEffect(file, env);
    yield* validateImageEffect(moderationFile, env);

    const { keyFromFile } = options;
    const key = yield* Effect.tryPromise({
      try: () => keyFromFile
        ? keyFromFile(file)
        : moderatedUploadKey(file, path, idempotencyKey),
      catch: () => new StorageValidationError({ message: "Invalid image file" }),
    });
    const approved = yield* moderateFileBytesEffect(moderationFile, env);
    if (!approved) {
      return privateJsonResponse({ approved: false });
    }

    const storedKey = yield* putFileToStorageEffect(file, key, env);
    return privateJsonResponse({ approved: true, key: storedKey });
  }).pipe(
    Effect.catchTags({
      StorageValidationError: (err) =>
        Effect.succeed(
          privateJsonResponse({ error: err.message, allowedTypes: err.allowedTypes }, { status: 400 }),
        ),
      StorageConfigError: (err) =>
        Effect.succeed(
          privateJsonResponse({ error: err.message }, { status: 500 }),
        ),
      StorageUploadError: (err) =>
        Effect.succeed(
          privateJsonResponse({ error: err.message }, { status: 500 }),
        ),
    }),
    Effect.catch((err: unknown) =>
      Effect.succeed(
        privateJsonResponse(
          {
            error:
              err instanceof Error ? err.message : "Preprocessing failed",
          },
          { status: 500 },
        ),
      ),
    ),
  );

export async function handleStorageImagePreprocess(
  request: Request,
  env: StorageRuntimeEnv,
  options?: ModeratedUploadOptions,
): Promise<Response> {
  return Effect.runPromise(handleStorageImagePreprocessEffect(request, env, options));
}

interface StorageUploadRouteOptions {
  /** Decides who may upload: without it, anyone on the internet could. */
  authorize: (upload: () => Promise<Response>) => Promise<Response>;
  moderated?: ModeratedUploadOptions;
  signedKey?: (upload: StorageUploadRequest) => string;
}

/** Dispatch both upload endpoints, or let the app handle unrelated requests. */
export function routeStorageUpload(
  request: Request,
  env: StorageRuntimeEnv,
  options: StorageUploadRouteOptions,
): Promise<Response> | undefined {
  if (request.method !== "POST") return;
  const { pathname } = new URL(request.url);
  if (pathname !== IMAGE_PREPROCESS_PATH && pathname !== SIGNED_UPLOAD_PATH) return;

  const upload = () => pathname === IMAGE_PREPROCESS_PATH
    ? handleStorageImagePreprocess(request, env, options.moderated)
    : handleStorageUpload(request, env, options.signedKey);

  return options.authorize(upload);
}
