# IdentityX Access SDK TS

TypeScript SDK focused on IdentityX API keys and project actors.

## Install

```bash
bun add @trieoh/identityx-access-sdk-ts
```

## Usage

```ts
import { createIdentityXAccessClient } from "@trieoh/identityx-access-sdk-ts";

const client = createIdentityXAccessClient({
  baseURL: "https://api.identityx.example",
  apiKey: "your-api-key",
});

// A key for one of the project's users. raw_key is shown only once.
const response = await client.apiKeys.create("project-id", {
  subject_id: "user-id",
  name: "My script",
  env: "prod",
});
const keys = await client.apiKeys.list("project-id", { subjectId: "user-id" });
await client.apiKeys.revoke("project-id", "api-key-id");

await client.actors.ban("project-id", "user-id", "Sent spam.");
await client.actors.unban("project-id", "user-id");

const actors = await client.actors.list("project-id");
const actor = await client.actors.getById("project-id", "actor-id");
const actorByEmail = await client.actors.getByEmail(
  "project-id",
  "person@example.com",
);
```

Use it on your server, with the key of one of the project's services. IdentityX
only sees the service, so check in your app who is asking, and keep a record of
it.
