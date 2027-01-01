import {
  deleteFromStorageEffect,
  putFileToStorageEffect,
  validateImageEffect,
} from "@trieoh/front-core/storage/worker";
import { Effect, Schema } from "effect";
import { bffConfig } from "@/features/auths/api/bff-handler";
import { privateJsonResponse } from "@/shared/lib/http-cache";
import {
  parseJwtPayload,
  signatureRequestTokenClaimsSchema,
  type SignatureRequestTokenClaims,
} from "../model/token";

const guid = Schema.String.check(Schema.isGUID());
const isGuid = Schema.is(guid);
const decodeSignatureRequest = Schema.decodeUnknownSync(
  Schema.Struct({ edition_id: guid, status: Schema.String }),
);

const refusal = (status: number, error: string) => privateJsonResponse({ error }, { status });
const deadLink = (status: number) =>
  refusal(status, "Este link de assinatura é inválido, expirou ou já foi usado.");

/**
 * Signs for a guest who opened the link from their email, without an account.
 *
 * Only the Univents API can tell whether a link is valid, and it does so when it
 * signs. So the Worker stores the image, asks the API to sign with it, and
 * removes it if the API refuses. The guest never gets to write to the storage.
 */
export async function handleFulfillSignature(request: Request, env: Env): Promise<Response> {
  if (request.headers.get("Origin") !== new URL(request.url).origin)
    return refusal(403, "Origem da requisição inválida.");

  const form = await request.formData().catch(() => null);
  const token = form?.get("token");
  const file = form?.get("file");
  if (typeof token !== "string" || !(file instanceof File))
    return refusal(400, "Envie o link e a imagem da assinatura.");
  const invalid = await Effect.runPromise(
    validateImageEffect(file, env).pipe(
      Effect.as(null),
      Effect.catch((error) => Effect.succeed(error.message)),
    ),
  );
  if (invalid) return refusal(400, invalid);

  const claims = parseJwtPayload<SignatureRequestTokenClaims>(token, signatureRequestTokenClaimsSchema);
  if (!claims || !isGuid(claims.request_id)) return deadLink(403);

  try {
    // Not proof that the link is valid, but it spares storing an image for a
    // request that is already closed.
    const found = await callUnivents(request, env, `/signature-requests/${claims.request_id}`);
    if (found.status === 404) return deadLink(404);
    if (!found.ok) throw new Error(`Reading the request answered ${found.status}`);
    const { edition_id, status } = decodeSignatureRequest(await found.json());
    if (status !== "pending") return deadLink(409);

    const key = `editions/${edition_id}/signatures/${crypto.randomUUID()}`;
    await Effect.runPromise(putFileToStorageEffect(file, key, env));

    // When this throws or answers a 5xx, the API may have signed already: the
    // image stays, since a signature without its image is worse than a stray file.
    const signed = await callUnivents(
      request,
      env,
      `/signature-requests/fulfill?token=${encodeURIComponent(token)}`,
      { image_url: key },
    );
    if (signed.ok) return privateJsonResponse(await signed.json(), { status: 201 });
    if (signed.status >= 500) throw new Error(`Signing answered ${signed.status}`);

    await Effect.runPromise(deleteFromStorageEffect(key, env)).catch((error) =>
      console.error("[signature] refused image was not removed", key, error));
    if ([403, 404, 409].includes(signed.status)) return deadLink(signed.status);
    throw new Error(`Signing answered ${signed.status}`);
  } catch (error) {
    console.error("[signature] signing failed", error);
    return refusal(502, "Não foi possível enviar sua assinatura. Tente novamente.");
  }
}

/** Calls the Univents API as the guest: no session, and the guest's IP for the rate limit. */
function callUnivents(request: Request, env: Env, path: string, body?: object) {
  const { apiBaseURL, bindings } = bffConfig(env);
  const headers = new Headers({ Accept: "application/json" });
  if (body) headers.set("Content-Type", "application/json");
  const clientIP = request.headers.get("CF-Connecting-IP");
  if (bindings?.api && clientIP) headers.set("X-Client-IP", clientIP);
  const url = apiBaseURL.replace(/\/+$/, "") + path;
  const init = {
    method: body ? "POST" : "GET",
    headers,
    body: body && JSON.stringify(body),
    redirect: "manual" as const,
  };
  return bindings?.api ? bindings.api.fetch(url, init) : fetch(url, init);
}
