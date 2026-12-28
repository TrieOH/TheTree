import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";

export const workspaceSearch = createSchema(
  Schema.Struct({
    org: Schema.optional(Schema.String),
    wallet: Schema.optional(Schema.String),
  }),
);

export function selectedWallet<T extends { id: string }>(
  wallets: readonly T[],
  id?: string,
) {
  return id ? wallets.find((wallet) => wallet.id === id) : wallets[0];
}
