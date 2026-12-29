import type { RefundStatus as Status } from "@trieoh/payssage-api/schemas";
import { StatusText } from "@/shared/ui/StatusText";
import { refundStatuses } from "../model/refunds";

const tones = { pending: "moving", succeeded: "good", failed: "bad" } as const;
export const RefundStatus = (props: { status: Status }) => (
  <StatusText tone={tones[props.status]}>
    {refundStatuses[props.status]}
  </StatusText>
);
