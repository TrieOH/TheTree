import {
  getSignatureQuery,
  getSignatureRequestQuery,
  listEditionSignatureRequestsQuery,
  listEditionSignaturesQuery,
} from "@gen/queries";

export const allSignaturesQueryOptions = (editionId: string) => ({
  ...listEditionSignaturesQuery(editionId),
  enabled: Boolean(editionId),
});

export const signatureQueryOptions = (sigId: string) => ({
  ...getSignatureQuery(sigId),
  enabled: Boolean(sigId),
});

export const allSignatureRequestsQueryOptions = (editionId: string) => ({
  ...listEditionSignatureRequestsQuery(editionId),
  enabled: Boolean(editionId),
});

export const signatureRequestQueryOptions = (requestId: string) => ({
  ...getSignatureRequestQuery(requestId),
  enabled: Boolean(requestId),
});

export * from "./query-keys";
