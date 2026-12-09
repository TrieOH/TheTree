export const PROFILE_TABS = ["about", "badges", "certificates", "purchases"] as const;
export type ProfileTab = (typeof PROFILE_TABS)[number];

export const PROFILE_TAB_LABELS: Record<ProfileTab, string> = {
  about: "Sobre",
  badges: "Crachás",
  certificates: "Certificados",
  purchases: "Compras",
};

/** Tabs anyone can open; the rest only make sense (and only load) for the owner. */
const PUBLIC_PROFILE_TABS: readonly ProfileTab[] = ["about", "badges"];

export const isProfileTabAvailable = (tab: ProfileTab, ownProfile: boolean) =>
  ownProfile || PUBLIC_PROFILE_TABS.includes(tab);

export const availableProfileTabs = (ownProfile: boolean) =>
  PROFILE_TABS.filter((tab) => isProfileTabAvailable(tab, ownProfile));
