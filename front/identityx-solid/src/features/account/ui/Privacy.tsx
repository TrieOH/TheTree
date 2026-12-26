import { AnalyticsPreference } from "./privacy/AnalyticsPreference";
import { DeactivateAccount } from "./privacy/DeactivateAccount";
import { ExportData } from "./privacy/ExportData";
import { ProfileVisibility } from "./privacy/ProfileVisibility";

export function Privacy() {
  return (
    <>
      <ProfileVisibility />
      <AnalyticsPreference />
      <ExportData />
      <DeactivateAccount />
    </>
  );
}
