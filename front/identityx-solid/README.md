# IdentityX Solid

The public home runs in Solid 2 with TanStack Router, Tailwind and Cloudflare static assets. Start it from the repository root with `bun identityx dev` and open <http://localhost:3000>.

The home uses the Solid SDK session to link to `/auth` when signed out and `/admin` when signed in. Both links stay on the current origin. The interactive examples use only local state.

Run `bun identityx tsc`, `bun identityx lint` and `bun identityx build` to check the app. The static site is emitted in `front/identityx-solid/dist/client`.

To preview the build, stop the dev server and run `bun identityx serve`. Both commands use port 3000 and fail if it is already in use.

Set `VITE_POSTHOG_KEY` in `wrangler.jsonc` to the public IdentityX PostHog project key for production builds. For local development, set it in `.env`. Analytics stays disabled when the key is empty.

Set `AUTH_SESSION_PASSWORD` (at least 32 characters) in `.env` for local development and as a secret on the production Worker. Sessions are managed by the BFF.

Run `bun identityx test` for the UI (jsdom) and Worker (Miniflare) suites. The full release lane runs both before the build.

Production browser tracing exports through `/api/traces/ingest`. Configure `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, and `OTEL_EXPORTER_OTLP_PROTOCOL` on the `identityx` Worker, using the same collector configuration as Univents.

## SDK and UI development

The app uses `workspace:*` for the Solid SDK and UI library. Run `bun install` from the repository root after switching branches. Vite and TypeScript read the SDK source directly through its package exports. No SDK aliases or prebuild are needed.

The SDK embeds shared controls from `@trieoh/ui-solid/auth`. Customize them through `AuthUIProvider` in `src/routes/auth.tsx`. Development uses `http://localhost:8080` unless `VITE_API_URL` is set.

To try a published SDK in this app only, run `bun --cwd front/identityx-solid add @trieoh/identityx-sdk-ts-solid@0.18.0` after that release is available. Keep the workspace dependency for live editing.

The browser accepts source images up to 10 MiB and converts avatars to 256 px squares before upload. The Worker defaults to 512 KiB per compressed multipart request, configurable via `STORAGE_IMAGE_MAX_SIZE_BYTES`.

Avatar uploads use presigned S3 PUTs after moderation. The bucket must accept
`x-amz-checksum-sha256` for PutObject and allow the app origin, PUT, and
`Content-Type`, `Cache-Control`, and `x-amz-checksum-sha256` in its CORS policy.
Set `STORAGE_IMAGE_ALLOWED_TYPES` to a comma-separated list of
`image/webp`, `image/png`, or `image/jpeg` (default `image/webp`).
`STORAGE_IMAGE_UPLOAD_EXPIRES_SECONDS` defaults to 300 seconds.
