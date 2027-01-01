import {
  getProductQuery,
  listEditionProductsQuery,
  listEditionStoreStockQuery,
  listProductVariantsQuery,
} from "@gen/queries";

export const productKeys = {
  all: ["univents", "products"] as const,
  storePages: () => ["products", "store-page"] as const,
  storePage: (slug: string, authenticated: boolean) =>
    [...productKeys.storePages(), slug, authenticated] as const,
  byEdition: (editionId: string) =>
    listEditionProductsQuery(editionId).queryKey,
  detail: (productId: string) => getProductQuery(productId).queryKey,
  variants: (productId: string) =>
    listProductVariantsQuery(productId).queryKey,
  stock: (editionId: string) =>
    listEditionStoreStockQuery(editionId).queryKey,
};
