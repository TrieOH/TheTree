import { useUsageAnalytics } from "@trieoh/front-core-react";
import { useId } from "react";
import { Card, CardContent } from "#/shared/ui/shadcn/card";
import { Label } from "#/shared/ui/shadcn/label";
import { Switch } from "#/shared/ui/shadcn/switch";

export function UsageAnalytics() {
  const { enabled, setEnabled } = useUsageAnalytics();
  const id = useId();
  return (
    <Card size="sm">
      <CardContent className="relative flex items-center justify-between gap-4">
        <div className="space-y-1.5">
          {/* Covers the card, so there is no need to aim at the switch. */}
          <Label
            htmlFor={id}
            className="cursor-pointer after:absolute after:inset-0"
          >
            Usage analytics
          </Label>
          <p id={`${id}-description`} className="text-xs text-muted-foreground">
            {enabled
              ? "After sign-in, we use your account ID without your email."
              : "Off in this browser."}
          </p>
        </div>
        <Switch
          id={id}
          aria-describedby={`${id}-description`}
          checked={enabled}
          onCheckedChange={setEnabled}
        />
      </CardContent>
    </Card>
  );
}
