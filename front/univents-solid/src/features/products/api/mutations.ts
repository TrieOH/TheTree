import { orvalData } from "@trieoh/api-client";
import { useQueryClient } from "@trieoh/front-core-solid";
import { withSpan } from "@trieoh/front-core/tracing/browser";
import {
  createInitialProduct,
  createProductVariant,
  deleteProduct,
  deleteProductVariant,
  patchProduct,
  patchProductVariant,
} from "@trieoh/univents-api";
import type {
  CreateInitialProductRequest,
  CreateProductVariantRequest,
  PatchProductRequest,
  PatchProductVariantRequest,
} from "@trieoh/univents-api/schemas";
import { apiEffect, useEffectMutation } from "@/shared/lib/effect-query";
import type {
  CreateInitialProductOutputI,
  ProductI,
  ProductPatchOutputI,
  VariantCreateOutputI,
  VariantI,
} from "../model";
import { invalidateStore } from "./cache";

export interface CreateInitialProductInput {
  editionId: string;
  data: CreateInitialProductOutputI;
}

export interface UpdateProductInput {
  productId: string;
  editionId: string;
  data: ProductPatchOutputI;
}

export interface DeleteProductInput {
  productId: string;
  editionId: string;
}

export interface CreateVariantInput {
  productId: string;
  data: VariantCreateOutputI;
}

export interface UpdateVariantInput {
  variantId: string;
  productId: string;
  data: Partial<VariantCreateOutputI>;
}

export interface DeleteVariantInput {
  editionId: string;
  variantId: string;
  productId: string;
}

export const createInitialProductEffect = (
  editionId: string,
  data: CreateInitialProductOutputI,
) =>
  apiEffect(() =>
    withSpan("action:product-create", () =>
      createInitialProduct(
        editionId,
        data as unknown as CreateInitialProductRequest,
      ).then(orvalData<ProductI>),
    ),
  );

export const updateProductEffect = (
  productId: string,
  data: ProductPatchOutputI,
) =>
  apiEffect(() =>
    withSpan("action:product-patch", () =>
      patchProduct(
        productId,
        data as unknown as PatchProductRequest,
      ).then(orvalData<ProductI>),
    ),
  );

export const deleteProductEffect = (productId: string) =>
  apiEffect(() =>
    withSpan("action:product-delete", () =>
      deleteProduct(productId).then(orvalData<{ success?: boolean }>),
    ),
  );

export const createVariantEffect = (
  productId: string,
  data: VariantCreateOutputI,
) =>
  apiEffect(() =>
    withSpan("action:variant-create", () =>
      createProductVariant(
        productId,
        data as unknown as CreateProductVariantRequest,
      ).then(orvalData<VariantI>),
    ),
  );

export const updateVariantEffect = (
  variantId: string,
  data: Partial<VariantCreateOutputI>,
) =>
  apiEffect(() =>
    withSpan("action:variant-patch", () =>
      patchProductVariant(
        variantId,
        data as unknown as PatchProductVariantRequest,
      ).then(orvalData<VariantI>),
    ),
  );

export const deleteVariantEffect = (variantId: string) =>
  apiEffect(() =>
    withSpan("action:variant-delete", () =>
      deleteProductVariant(variantId).then(orvalData<{ success?: boolean }>),
    ),
  );

export const useCreateInitialProductMutation = () => {
  const queryClient = useQueryClient();
  return useEffectMutation({
    mutationEffect: ({ editionId, data }: CreateInitialProductInput) =>
      createInitialProductEffect(editionId, data),
    onSuccess: (_, { editionId }) =>
      invalidateStore(queryClient, { kind: "product", editionId }),
  });
};

export const useUpdateProductMutation = () => {
  const queryClient = useQueryClient();
  return useEffectMutation({
    retryTransient: true,
    mutationEffect: ({ productId, data }: UpdateProductInput) =>
      updateProductEffect(productId, data),
    onSuccess: (_, { editionId, productId }) =>
      invalidateStore(queryClient, { kind: "product", editionId, productId }),
  });
};

export const useDeleteProductMutation = () => {
  const queryClient = useQueryClient();
  return useEffectMutation({
    mutationEffect: ({ productId }: DeleteProductInput) =>
      deleteProductEffect(productId),
    onSuccess: (_, { editionId, productId }) =>
      invalidateStore(queryClient, { kind: "product", editionId, productId }),
  });
};

export const useCreateVariantMutation = () => {
  const queryClient = useQueryClient();
  return useEffectMutation({
    mutationEffect: ({ productId, data }: CreateVariantInput) =>
      createVariantEffect(productId, data),
    onSuccess: (variant, { productId }) =>
      invalidateStore(queryClient, { kind: "variant", editionId: variant.edition_id, productId }),
  });
};

export const useUpdateVariantMutation = () => {
  const queryClient = useQueryClient();
  return useEffectMutation({
    retryTransient: true,
    mutationEffect: ({ variantId, data }: UpdateVariantInput) =>
      updateVariantEffect(variantId, data),
    onSuccess: (variant, { productId }) =>
      invalidateStore(queryClient, { kind: "variant", editionId: variant.edition_id, productId }),
  });
};

export const useDeleteVariantMutation = () => {
  const queryClient = useQueryClient();
  return useEffectMutation({
    mutationEffect: ({ variantId }: DeleteVariantInput) =>
      deleteVariantEffect(variantId),
    onSuccess: (_, { editionId, productId }) =>
      invalidateStore(queryClient, { kind: "variant", editionId, productId }),
  });
};
