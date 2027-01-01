import {
  getCheckoutQuery,
  listEditionPurchasesQuery,
  listMyPurchasesQuery,
} from "@gen/queries";

export const purchaseKeys = {
  page: (slug: string, authenticated: boolean) =>
    ["purchases", "page", slug, authenticated] as const,
  mine: () => listMyPurchasesQuery().queryKey,
  detail: (purchaseId: string) => getCheckoutQuery(purchaseId).queryKey,
  catalog: (purchaseId: string) =>
    ["purchases", "catalog", purchaseId] as const,
  edition: (editionId: string) => listEditionPurchasesQuery(editionId).queryKey,
};
