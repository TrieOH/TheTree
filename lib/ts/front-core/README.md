# @trieoh/front-core

Framework-free core shared by the Tria apps: the IdentityX BFF (cookie session,
transport, operation handlers), image upload primitives, and browser/server OpenTelemetry wiring.

Nothing here imports React or Solid, so the same code runs in the React apps'
TanStack Start server functions, in the Solid app's Worker, in a plain Node
script and in tests. The framework bindings sit in siblings:

| Package | Contains |
|---|---|
| `@trieoh/front-core` (this) | `auth/bff/*`, `storage/*`, `tracing/*` |
| [`@trieoh/front-core-react`](../front-core-react) | TanStack Start client adapter + BFF server binding, providers, guards, `useAuthActions` |
| [`@trieoh/front-core-solid`](../front-core-solid) | `QueryClient` provider + auth-context updater |

Most consumers import a subpath rather than the root barrel:

```ts
import { httpBffTransport } from "@trieoh/front-core/auth/bff/client";
import { createBffHandler, openBffSession } from "@trieoh/front-core/auth/bff/handler";
import { encodeWebP, postImageForModeration } from "@trieoh/front-core/storage/browser";
import { moderateImage } from "@trieoh/front-core/storage/moderation";
import { withSpan } from "@trieoh/front-core/tracing/browser";
```

The name suffix is the framework contract — see *Package boundaries* in the root
`README.md`, enforced by `bun check:boundaries`.

The HTTP BFF transport sends the operation and input with the same-origin
session cookie and forwards trace context. Apps set their API URLs, cookie
options, and route policy on the Worker. Use `openBffSession` for Worker
routes outside the JSON endpoint that need the same session.

Use `encodeWebP` for a bounded image or square thumbnail and
`postImageForModeration` for the shared multipart endpoint. The Worker uses
`moderateImage` to classify the result. Each app defines its upload limits,
object keys, and storage strategy. IdentityX signs an upload after approving
the avatar, and Univents supports both signed and Worker-mediated uploads.
