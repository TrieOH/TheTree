import type { ListWalletIntentsParams } from "@trieoh/payssage-api/schemas";

export const organizationKeys = {
  all: ["organizations"] as const,
  members: (actorId: string | undefined, org: string) =>
    [...organizationKeys.all, actorId, "members", org] as const,
  invitations: (actorId: string | undefined) =>
    [...organizationKeys.all, actorId, "invitations"] as const,
  /** The ones an organization sent, that nobody answered yet. */
  openInvitations: (actorId: string | undefined, org: string) =>
    [...organizationKeys.all, actorId, "open-invitations", org] as const,
  deleted: (actorId?: string) =>
    [...organizationKeys.all, actorId, "deleted"] as const,
  list: (actorId?: string) =>
    [...organizationKeys.all, actorId, "list"] as const,
};

export const walletKeys = {
  all: ["wallets"] as const,
  list: (actorId?: string, organizationId?: string) =>
    [...walletKeys.all, actorId, organizationId] as const,
  deleted: (actorId?: string, organizationId?: string) =>
    [...walletKeys.all, actorId, organizationId, "deleted"] as const,
  sandboxPreview: (walletId: string) =>
    ["wallet-sandbox-preview", walletId] as const,
};

/** Whose payments: a wallet's, or of every wallet of an account or organization. */
export interface PaymentSource {
  id: string;
  /** Payments of the two sides are never together. */
  sandbox: boolean;
  every?: { org?: string };
}
export const transactionKeys = {
  all: ["transactions"] as const,
  /** The lists that go through more than one wallet. */
  every: (actorId: string | undefined) =>
    [...transactionKeys.all, actorId, "every"] as const,
  of: (actorId: string | undefined, { id, every }: PaymentSource) =>
    every
      ? ([...transactionKeys.every(actorId), every.org ?? ""] as const)
      : ([...transactionKeys.all, actorId, id] as const),
  list: (
    actorId: string | undefined,
    source: PaymentSource,
    params: ListWalletIntentsParams,
  ) => [...transactionKeys.of(actorId, source), params] as const,
  report: (
    actorId: string | undefined,
    source: PaymentSource,
    params: ListWalletIntentsParams,
  ) => [...transactionKeys.of(actorId, source), "report", params] as const,
  one: (
    actorId: string | undefined,
    id: string,
    part: "payment" | "timeline" | "refunds" | "disputes",
  ) => [...transactionKeys.all, actorId, "one", id, part] as const,
};

/** Keys of a list that belongs to one wallet, with its filters after it. */
const inWallet = <Name extends string>(name: Name) => ({
  all: [name] as const,
  list: (actorId: string | undefined, walletId: string, ...rest: unknown[]) =>
    [name, actorId, walletId, ...rest] as const,
});

export const refundKeys = inWallet("refunds");
export const disputeKeys = inWallet("disputes");
export const sellerKeys = {
  ...inWallet("sellers"),
  /** What each one sold. */
  reports: ["seller-reports"] as const,
  report: (
    actorId: string | undefined,
    walletId: string,
    params: { since?: string; until?: string; sandbox: boolean },
  ) => [...sellerKeys.reports, actorId, walletId, params] as const,
};
export const groupKeys = {
  ...inWallet("groups"),
  /** With what was paid in it. */
  totals: ["group-totals"] as const,
  one: (
    actorId: string | undefined,
    walletId: string,
    id: string,
    ...rest: unknown[]
  ) => [...groupKeys.totals, actorId, walletId, id, ...rest] as const,
};
export const keyKeys = inWallet("wallet-keys");
export const webhookKeys = inWallet("webhooks");
export const auditKeys = inWallet("audit-log");
export const collectorKeys = inWallet("collectors");
export const providerKeys = { all: ["providers"] as const };
export const notificationKeys = {
  all: ["notifications"] as const,
  list: (actorId?: string, cursor?: string) =>
    [...notificationKeys.all, actorId, cursor] as const,
};
/** Asked for again every time, since it is what someone decides by. */
export const previewKeys = {
  deletion: (kind: string, id: string) =>
    ["deletion-preview", kind, id] as const,
  closing: (actorId?: string) => ["closing-preview", actorId] as const,
  collector: (id: string) => ["collector-preview", id] as const,
};
export const transferKeys = {
  all: ["transfers"] as const,
  list: (actorId?: string) => [...transferKeys.all, actorId] as const,
};

export const accountKeys = {
  profile: (id?: string) => ["account", "profile", id] as const,
};
