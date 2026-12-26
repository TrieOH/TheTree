import { Label, Switch } from "@trieoh/ui-solid";
import { createUniqueId } from "solid-js";
import type { LegalLocale } from "../lib/legal-documents";
import { setAnalyticsOptOut, useAnalyticsOptOut } from "../providers/posthog";
import { accountText } from "./text";

export function UsageAnalytics(props: { locale: LegalLocale }) {
  const text = () => accountText(props.locale).usage;
  const optedOut = useAnalyticsOptOut();
  const id = createUniqueId();
  return (
    <div class="relative flex items-center justify-between gap-5 p-4">
      <div class="min-w-0">
        {/* Covers the row, so there is no need to aim at the switch. */}
        <Label
          for={id}
          class="cursor-pointer text-sm font-semibold after:absolute after:inset-0"
        >
          {text().title}
        </Label>
        <p
          id={`${id}-description`}
          class="mt-1 text-xs leading-relaxed text-muted-foreground"
        >
          {optedOut() ? text().off : text().on}
        </p>
      </div>
      <Switch
        id={id}
        aria-describedby={`${id}-description`}
        checked={!optedOut()}
        onChange={(enabled) => {
          setAnalyticsOptOut(!enabled);
        }}
      />
    </div>
  );
}
