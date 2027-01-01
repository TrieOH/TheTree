import {
  getSignatureQuery,
  getSignatureRequestQuery,
  listEditionSignatureRequestsQuery,
  listEditionSignaturesQuery,
} from "@gen/queries";

export const signatureKeys = {
  all: ["univents", "signatures"] as const,
  lists: () => listEditionSignaturesQuery.queryKey,
  byEdition: (editionId: string) =>
    listEditionSignaturesQuery(editionId).queryKey,
  byId: (signatureId: string) => getSignatureQuery(signatureId).queryKey,
  requests: () => listEditionSignatureRequestsQuery.queryKey,
  requestsByEdition: (editionId: string) =>
    listEditionSignatureRequestsQuery(editionId).queryKey,
  requestById: (requestId: string) =>
    getSignatureRequestQuery(requestId).queryKey,
};
