import { accountSecurityPath } from "./features/auths/lib/account-security";
import { handleSecurity } from "./features/auths/api/security-handler";
import { TRACES_INGEST_PATH } from "@trieoh/front-core/tracing/constants";
import { handleTracesIngest } from "@trieoh/front-core/tracing/ingest";
import { BFF_PATH, handleBffRequest } from "./features/auths/api/bff-handler";
import { handleActorEmailsRequest } from "./features/events/api/actor-emails-handler";
import { handleFulfillSignature } from "./features/signatures/api/fulfill-handler";
import { FULFILL_SIGNATURE_PATH } from "./features/signatures/model/token";
import { authorizeUpload } from "./features/storage/api/authorize-upload";
import { routeStorageUpload } from "@trieoh/front-core/storage/worker";

export default {
  // `ctx` is optional so tests and callers that only care about routing can
  // skip it; the runtime always provides it.
  async fetch(request: Request, env: Env, ctx?: ExecutionContext): Promise<Response> {
    const url = new URL(request.url);
    if (request.method === "POST") {
      if (url.pathname === accountSecurityPath) return handleSecurity(request, env, ctx);

      if (url.pathname === BFF_PATH) {
        return handleBffRequest(request, env, ctx);
      }

      if (url.pathname === "/api/actors/emails") {
        return handleActorEmailsRequest(request, env, ctx);
      }

      if (url.pathname === FULFILL_SIGNATURE_PATH) {
        return handleFulfillSignature(request, env);
      }

      if (url.pathname === TRACES_INGEST_PATH) {
        return handleTracesIngest(request, env);
      }
    }
    const upload = routeStorageUpload(request, env, {
      authorize: (handle) => authorizeUpload(request, env, ctx, handle),
    });
    return upload ?? env.ASSETS.fetch(request);
  },
};
