# IdentityX Solid

The public home runs in Solid 2 with TanStack Router, Tailwind and Cloudflare static assets. Start it from the repository root with `pnpm identityx-solid dev` and open <http://localhost:3000>.

The home uses the Solid SDK session to link to `/auth` when signed out and `/admin` when signed in. Both links stay on the current origin. The interactive examples use only local state.

Run `pnpm identityx-solid tsc`, `pnpm identityx-solid lint` and `pnpm identityx-solid build` to check the app. The static site is emitted in `front/identityx-solid/dist/client`.

To preview the build, stop the dev server and run `pnpm identityx-solid serve`. Both commands use port 3000 and fail if it is already in use.

## SDK and UI development

The app uses `workspace:*` for the Solid SDK and UI library. Run `pnpm install` from the repository root after switching branches. Vite and TypeScript read the SDK source directly through its package exports. No SDK aliases or prebuild are needed.

The SDK embeds shared controls from `@trieoh/ui-solid/auth`. Customize them through `AuthUIProvider` in `src/routes/auth.tsx`. Development uses `http://localhost:8080` unless `VITE_API_URL` is set.

To try a published SDK in this app only, run `pnpm -C front/identityx-solid add @trieoh/identityx-sdk-ts-solid@0.18.0` after that release is available. Keep the workspace dependency for live editing.
