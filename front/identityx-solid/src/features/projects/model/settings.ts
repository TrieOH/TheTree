export const settingsTabs = [
  "general",
  "verification",
  "bans",
  "activity",
] as const;
export type SettingsTab = (typeof settingsTabs)[number];
