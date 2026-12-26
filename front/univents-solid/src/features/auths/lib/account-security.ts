import { Schema } from "effect";

export const accountSecurityPath = "/api/account/security";
export const identifier = Schema.String.check(Schema.isGUID());

export const accountRequest = Schema.Union([
  Schema.Struct({
    action: Schema.Literal("password"),
    current_password: Schema.String,
    new_password: Schema.String,
    revoke_api_keys: Schema.optional(Schema.Boolean),
  }),
  Schema.Struct({ action: Schema.Literal("list") }),
  Schema.Struct({
    action: Schema.Literal("create"),
    name: Schema.String.check(Schema.isPattern(/\S/)),
  }),
  Schema.Struct({ action: Schema.Literal("revoke"), id: identifier }),
]);

export const keyFields = {
  id: identifier,
  name: Schema.String,
  display_prefix: Schema.String,
  revoked_at: Schema.NullOr(Schema.String),
  expires_at: Schema.NullOr(Schema.String),
};

const keyInfo = Schema.Struct(keyFields);
export type KeyInfo = typeof keyInfo.Type;
export const keyList = Schema.Struct({ items: Schema.Array(keyInfo) });
export const createdKey = Schema.Struct({ raw_key: Schema.NonEmptyString });
