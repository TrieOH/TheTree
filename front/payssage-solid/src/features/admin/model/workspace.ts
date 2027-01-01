import {
  createSchema,
  Schema,
  type Infer,
} from "@trieoh/front-core-solid/effect-schema";
import type { OrganizationRole } from "@trieoh/payssage-api/schemas";

export const workspaceSearch = createSchema(
  Schema.Struct({
    org: Schema.optional(Schema.String),
    wallet: Schema.optional(Schema.String),
  }),
);
export type WorkspaceSearch = Infer<typeof workspaceSearch>;

export function selectedWallet<T extends { id: string }>(
  wallets: readonly T[],
  id?: string,
) {
  return id ? wallets.find((wallet) => wallet.id === id) : wallets[0];
}

const ranks: Record<OrganizationRole, number> = {
  member: 0,
  finance: 1,
  admin: 2,
  owner: 3,
};
/** Each role also does what the ones before it do. */
export const roleReaches = (
  role: OrganizationRole | undefined,
  least: OrganizationRole,
) => role !== undefined && ranks[role] >= ranks[least];
