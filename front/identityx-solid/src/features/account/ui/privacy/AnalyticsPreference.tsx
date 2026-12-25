import {
  isAnalyticsOptedOut,
  setAnalyticsOptOut,
} from "@trieoh/front-core-solid";
import { createSignal } from "solid-js";
import BarChart3 from "~icons/lucide/bar-chart-3";
import { SettingToggle } from "../SettingToggle";

/** Kept in this browser, so it works even when the API doesn't. */
export function AnalyticsPreference() {
  const [enabled, setEnabled] = createSignal(!isAnalyticsOptedOut());

  return (
    <SettingToggle
      icon={<BarChart3 class="size-5" />}
      title="Usage analytics"
      description={(on) =>
        on
          ? "Anonymous product analytics is on after sign-in (account ID only, never your email)."
          : "Usage analytics is turned off on this browser."
      }
      checked={enabled()}
      onChange={(next) => {
        setAnalyticsOptOut(!next);
        setEnabled(next);
      }}
    />
  );
}
