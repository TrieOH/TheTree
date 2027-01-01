import { answerPeople } from "./features/organizations/api/people-handler";
import { PEOPLE_PATH } from "./features/organizations/model/people";
import { avatarKey } from "./features/storage/api/avatar-format";
import {
  routeStorageUpload,
  type StorageRuntimeEnv,
} from "@trieoh/front-core/storage/worker";
import { IMAGE_PREPROCESS_PATH } from "@trieoh/front-core/storage/routes";
import type { ApiBinding } from "@trieoh/front-core/auth/bff/core";
import { BFF_PATH } from "@trieoh/front-core/auth/bff/constants";
import { TRACES_INGEST_PATH } from "@trieoh/front-core/tracing/constants";
import {
  handleTracesIngest,
  type TracesIngestEnv,
} from "@trieoh/front-core/tracing/ingest";
import {
  createBffHandler,
  openBffSession,
} from "@trieoh/front-core/auth/bff/handler";

interface Env extends StorageRuntimeEnv, TracesIngestEnv {
  ASSETS: { fetch(request: Request): Promise<Response> };
  VITE_AUTH_API_URL: string;
  VITE_TRIEOH_AUTH_PROJECT_ID: string;
  VITE_API_URL: string;
  AUTH_SESSION_PASSWORD: string;
  IDENTITYX_ACCESS_API_KEY?: string;
  /** The APIs' `Website` entrypoints (service bindings). */
  IDENTITYX_API: ApiBinding;
  PAYSSAGE_API: ApiBinding;
}

export default {
  fetch(request: Request, env: Env) {
    const url = new URL(request.url);
    if (url.pathname === TRACES_INGEST_PATH) return handleTracesIngest(request, env);
    if (![BFF_PATH, IMAGE_PREPROCESS_PATH, PEOPLE_PATH].includes(url.pathname))
      return env.ASSETS.fetch(request);
    if (request.method !== "POST") {
      return new Response(null, { status: 405, headers: { Allow: "POST" } });
    }
    const origin = request.headers.get("Origin");
    if (origin && origin !== url.origin)
      return new Response(null, { status: 403 });
    const config = {
      identityX: {
        baseURL: env.VITE_AUTH_API_URL,
        projectId: env.VITE_TRIEOH_AUTH_PROJECT_ID,
      },
      apiBaseURL: env.VITE_API_URL,
      // `vite dev` has no API Workers to bind to: it calls the VITE_* URLs.
      bindings:
        import.meta.env.MODE === "development"
          ? undefined
          : { identityX: env.IDENTITYX_API, api: env.PAYSSAGE_API },
      session: {
        name: "payssage-solid-auth",
        password: env.AUTH_SESSION_PASSWORD,
        secure: true,
      },
    };
    if (url.pathname === IMAGE_PREPROCESS_PATH) {
      if (!origin) return new Response(null, { status: 403 });
      if (
        !env.S3_ENDPOINT ||
        !env.S3_BUCKET ||
        !env.S3_ACCESS_KEY_ID ||
        !env.S3_SECRET_ACCESS_KEY
      )
        return new Response(null, { status: 503 });
      return (
        routeStorageUpload(request, env, {
          moderated: { keyFromFile: avatarKey, moderateStoredFile: true },
          authorize: async (upload) => {
            const { bff, cookie } = await openBffSession(request, config);
            const result = await bff.introspect();
            return cookie.applyTo(
              result.success
                ? await upload()
                : new Response(null, { status: result.code }),
            );
          },
        }) ?? new Response(null, { status: 404 })
      );
    }
    if (!request.headers.get("Content-Type")?.startsWith("application/json")) {
      return new Response(null, { status: 415 });
    }
    if (url.pathname === PEOPLE_PATH) {
      if (!origin) return new Response(null, { status: 403 });
      const apiKey = env.IDENTITYX_ACCESS_API_KEY;
      if (!apiKey) return new Response(null, { status: 503 });
      return openBffSession(request, config).then((session) =>
        answerPeople(request, session, {
          identityX: { ...config.identityX, apiKey },
          binding: config.bindings?.identityX,
        }),
      );
    }
    return createBffHandler(config)(request);
  },
};
