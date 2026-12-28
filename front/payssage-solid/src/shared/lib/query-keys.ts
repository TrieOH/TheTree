export const organizationKeys = {
  all: ["organizations"] as const,
  list: (actorId?: string) => [...organizationKeys.all, actorId] as const,
};

export const walletKeys = {
  all: ["wallets"] as const,
  list: (actorId?: string, organizationId?: string) =>
    [...walletKeys.all, actorId, organizationId] as const,
};
