# IdentityX Solid

The public home runs in Solid 2 with TanStack Router, Tailwind and Cloudflare static assets. Start it from the repository root with `pnpm identityx-solid dev` and open <http://localhost:3000>.

The home uses the Solid SDK session to link to `/auth` when signed out and `/admin` when signed in. Both links stay on the current origin. The interactive examples use only local state.

Run `pnpm identityx-solid tsc`, `pnpm identityx-solid lint` and `pnpm identityx-solid build` to check the app. The static site is emitted in `front/identityx-solid/dist/client`.

To preview the build, stop the dev server and run `pnpm identityx-solid serve`. Both commands use port 3000 and fail if it is already in use.
