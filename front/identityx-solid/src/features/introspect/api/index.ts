import { getJWKS } from "@trieoh/identityx-api";
import type { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { assertDataResponse } from "@/shared/lib/api-response";
import { appQueryClient } from "@/shared/lib/query-client";
import { tokenProject, type Identity } from "../model/claims";
import type { DecodedToken } from "../model/credential";
import {
  findKey,
  isIdentityXAlgorithm,
  verifySignature,
  type PublicKey,
  type SignatureCheck,
} from "../model/signature";

/** The public keys of a project, or the platform's own. */
function publicKeysQueryOptions(projectId?: string) {
  return {
    queryKey: ["introspect", "keys", projectId ?? "platform"] as const,
    queryFn: async (): Promise<PublicKey[]> => {
      const result = await getJWKS(
        projectId ? { project_id: projectId } : undefined,
      );
      assertDataResponse(result);
      return result.data.keys ?? [];
    },
  };
}

async function checkSignature(token: DecodedToken): Promise<SignatureCheck> {
  if (!isIdentityXAlgorithm(token)) return "foreign";
  const options = publicKeysQueryOptions(tokenProject(token));
  const key =
    findKey(token, await appQueryClient.query(options)) ??
    // Keys rotate, so the one it names may be newer than the ones kept here.
    findKey(token, await appQueryClient.query({ ...options, staleTime: 0 }));
  return key ? verifySignature(token, key) : "unknown-key";
}

// Nothing pasted here outlives the page: both queries drop it once unused.
export function signatureQueryOptions(token: DecodedToken | undefined) {
  return {
    queryKey: ["introspect", "signature", token?.raw ?? ""] as const,
    queryFn: () => checkSignature(token!),
    enabled: Boolean(token),
    gcTime: 0,
  };
}

/** Asks IdentityX who an API key belongs to, or who is signed in here. */
export function identityQueryOptions(
  auth: ReturnType<typeof useAuth>["auth"],
  source: { apiKey?: string } | undefined,
) {
  return {
    queryKey: ["introspect", "identity", source?.apiKey ?? "session"] as const,
    queryFn: async (): Promise<Identity> => {
      const result = await auth.introspect(source?.apiKey);
      if (!result.success) throw result;
      return result.data;
    },
    enabled: Boolean(source),
    gcTime: 0,
    staleTime: 0,
  };
}
