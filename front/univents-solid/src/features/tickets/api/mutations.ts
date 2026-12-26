import { orvalData } from "@trieoh/api-client";
import { useQueryClient } from "@trieoh/front-core-solid";
import { withSpan } from "@trieoh/front-core/tracing/browser";
import { createTicketType, patchTicketType } from "@trieoh/univents-api";
import type {
  CreateTicketTypeRequest,
  PatchTicketTypeRequest,
  TicketType,
} from "@trieoh/univents-api/schemas";
import { apiEffect, useEffectMutation } from "@/shared/lib/effect-query";
import { invalidateStore } from "@/features/products/api/cache";

export interface CreateTicketInput {
  editionId: string;
  data: CreateTicketTypeRequest;
}

export interface PatchTicketInput {
  ticketId: string;
  editionId: string;
  data: PatchTicketTypeRequest;
}

export const createTicketEffect = (
  editionId: string,
  data: CreateTicketTypeRequest,
) =>
  apiEffect(() =>
    withSpan("action:ticket-create", () =>
      createTicketType(editionId, data).then(orvalData<TicketType>),
    ),
  );

export const patchTicketEffect = (
  ticketId: string,
  data: PatchTicketTypeRequest,
) =>
  apiEffect(() =>
    withSpan("action:ticket-patch", () =>
      patchTicketType(ticketId, data).then(orvalData<TicketType>),
    ),
  );

export const useCreateTicketMutation = () => {
  const queryClient = useQueryClient();
  return useEffectMutation({
    mutationEffect: ({ editionId, data }: CreateTicketInput) =>
      createTicketEffect(editionId, data),
    onSuccess: (_, { editionId }) => invalidateStore(queryClient, { kind: "ticket", editionId }),
  });
};

export const usePatchTicketMutation = () => {
  const queryClient = useQueryClient();
  return useEffectMutation({
    retryTransient: true,
    mutationEffect: ({ ticketId, data }: PatchTicketInput) =>
      patchTicketEffect(ticketId, data),
    onSuccess: (_, { editionId }) => invalidateStore(queryClient, { kind: "ticket", editionId }),
  });
};
