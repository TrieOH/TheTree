import {
  hardCreateIntentMutation,
  testmodeRefundIntentMutation,
} from "@gen/queries";
import type { HardCreateIntentRequest } from "@trieoh/payssage-api/schemas";
import { useMutation } from "@trieoh/front-core-solid";
import { useMoneyMoved } from "@/features/transactions/api";
import { send } from "@/shared/lib/queries";

export const useSimulatePayment = () =>
  useMutation({
    mutationFn: (data: HardCreateIntentRequest) =>
      send(hardCreateIntentMutation, { data }),
    onSuccess: useMoneyMoved(),
  });
export const useSimulateRefund = (intentId: string) =>
  useMutation({
    mutationFn: () => send(testmodeRefundIntentMutation, { intentId }),
    onSettled: useMoneyMoved(),
  });
