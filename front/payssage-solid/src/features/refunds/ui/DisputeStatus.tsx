import type { DisputeStatus as Status } from "@trieoh/payssage-api/schemas";
import { StatusText } from "@/shared/ui/StatusText";
import { disputeStatuses } from "../model/refunds";

const tones = { opened: "moving", won: "good", lost: "bad" } as const;
export const DisputeStatus = (props: { status: Status }) => (
  <StatusText tone={tones[props.status]}>
    {disputeStatuses[props.status]}
  </StatusText>
);
