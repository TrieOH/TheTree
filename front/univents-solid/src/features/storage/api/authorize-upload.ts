import { openBffSession } from "@trieoh/front-core/auth/bff/handler";
import { bffConfig } from "@/features/auths/api/bff-handler";
import { privateJsonResponse } from "@/shared/lib/http-cache";

const refusal = (status: number, error: string) => privateJsonResponse({ error }, { status });

/** Lets an upload through for a person signed in to Univents, from our own pages. */
export async function authorizeUpload(
  request: Request,
  env: Env,
  ctx: ExecutionContext | undefined,
  upload: () => Promise<Response>,
): Promise<Response> {
  if (request.headers.get("Origin") !== new URL(request.url).origin)
    return refusal(403, "Origem da requisição inválida.");

  const { bff, cookie } = await openBffSession(request, bffConfig(env, ctx));
  // Checking the session may refresh or end it, so every answer from here on
  // has to carry the cookie.
  const refuse = (status: number, error: string) => cookie.applyTo(refusal(status, error));

  const identity = await bff.introspect().catch(() => null);
  if (!identity || (!identity.success && ![401, 403].includes(identity.code)))
    return refuse(502, "Não foi possível verificar sua sessão. Tente novamente.");

  const user = identity.data?.subject;
  const project = env.VITE_TRIEOH_AUTH_PROJECT_ID;
  if (
    !identity.success ||
    identity.data?.cred?.type !== "token" ||
    user?.type !== "human" ||
    !user.id ||
    !project ||
    user.project_id !== project
  )
    return refuse(401, "Entre na sua conta para enviar imagens.");

  return cookie.applyTo(await upload());
}
