import { hardCreateIntent, testmodeRefundIntent } from "@trieoh/payssage-api";
import type { HardCreateIntentRequest } from "@trieoh/payssage-api/schemas";
import { useMutation } from "@trieoh/front-core-solid";
import { useMoneyMoved } from "@/features/transactions/api";
import { dataOf } from "@/shared/lib/api-response";

export const useSimulatePayment = () =>
  useMutation({
    mutationFn: (input: HardCreateIntentRequest) =>
      dataOf(hardCreateIntent(input)),
    onSuccess: useMoneyMoved(),
  });
export const useSimulateRefund = (intentId: string) =>
  useMutation({
    mutationFn: () => dataOf(testmodeRefundIntent(intentId)),
    onSettled: useMoneyMoved(),
  });
