import type { SupportedOAuthProviders } from "@trieoh/identityx-api/schemas";
import { createSchema, minLength, pattern, Schema } from "@trieoh/front-core-solid/effect-schema";

export const SUPPORTED_OAUTH_PROVIDERS: readonly {
  value: SupportedOAuthProviders;
  label: string;
}[] = [
  { value: "google", label: "Google" },
  { value: "github", label: "GitHub" },
];

const httpUrl = pattern(/^https?:\/\/.+/, {
  message: "Enter a valid http:// or https:// callback URL.",
});

export const createOAuthProviderSchema = createSchema(
  Schema.Struct({
    provider: Schema.Literals(["google", "github"]),
    client_id: Schema.String.pipe(
      minLength(1, { message: "Enter a client ID." }),
    ),
    client_secret: Schema.String.pipe(
      minLength(1, { message: "Enter a client secret." }),
    ),
    callback_url: Schema.String.pipe(
      minLength(1, { message: "Enter a callback URL." }),
      httpUrl,
    ),
  }),
);

export const updateOAuthProviderSchema = createSchema(
  Schema.Struct({
    client_id: Schema.String.pipe(
      minLength(1, { message: "Enter a client ID." }),
    ),
    client_secret: Schema.optional(Schema.String),
    callback_url: Schema.String.pipe(
      minLength(1, { message: "Enter a callback URL." }),
      httpUrl,
    ),
  }),
);
