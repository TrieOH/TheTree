import {
  useAnalyticsOptOut,
  setAnalyticsOptOut,
} from "@trieoh/front-core-solid";
import BarChart3 from "~icons/lucide/bar-chart-3";
import { SettingToggle } from "../SettingToggle";

/** Kept in this browser, so it works even when the API doesn't. */
export function AnalyticsPreference() {
  const optedOut = useAnalyticsOptOut();
  const enabled = () => !optedOut();

  return (
    <SettingToggle
      icon={<BarChart3 class="size-5" />}
      title="Usage analytics"
      description={(on) =>
        on
          ? "After sign-in, usage analytics uses your account ID without your email."
          : "Usage analytics is turned off on this browser."
      }
      checked={enabled()}
      onChange={(next) => {
        setAnalyticsOptOut(!next);
      }}
    />
  );
}
