import { tanstackRouter } from "@tanstack/router-plugin/vite";
import { defineConfig } from "vitest/config";
import solid from "@solidjs/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import Icons from "unplugin-icons/vite";
import { cloudflare } from "@cloudflare/vite-plugin";
import { loadWranglerVars } from "@trieoh/front-core/vite/wrangler-vars";

export default defineConfig(({ command, mode }) => {
  // production VITE_* config comes from wrangler.jsonc vars
  loadWranglerVars(command);

  return {
    resolve: { tsconfigPaths: true },

    // Turnkey client mode: no index.html and no mount file — the plugin
    // generates the entries around src/App.tsx, wrapped in src/Document.tsx
    // (or a built-in shell). `vite build` prerenders the shell into
    // dist/client/index.html and emits a purely static dist/client.
    plugins: [
      // The Cloudflare plugin owns worker environments and rejects the
      // `resolve.external` that Vitest injects, so keep it out of test runs.
      ...(mode === "test" ? [] : [cloudflare()]),
      tailwindcss(),
      Icons({ compiler: "solid" }),
      // Scans src/routes and generates src/routeTree.gen.ts — the typed route
      // tree — on dev and build. Must be registered before solid().
      // Route tests mount components directly. Load them before the DOM assertion timer starts.
      tanstackRouter({ target: "solid", autoCodeSplitting: mode !== "test" }),
      // Client mode only for now: TanStack's SSR needs per-request router
      // wiring (router.load() + dehydration) that the generated streaming
      // entry doesn't perform — see the README's SSR note.
      solid({ start: true, diagnostics: true }),
    ],
    server: { port: 3001, strictPort: true },
    preview: { port: 3001, strictPort: true },
    test: {
      environment: "jsdom",
      environmentOptions: {
        jsdom: {
          url: "http://localhost:3000",
        },
      },
      globals: false,
      setupFiles: ["./tests/ui/setup.ts"],
      isolate: true,
      // UI/component tests live here; Worker and handler tests run inside workerd
      // through vitest.workers.config.ts.
      include: ["tests/ui/**/*.test.{ts,tsx}"],
    },
    build: {
      target: "esnext",
      // Keep images as asset files instead of inlining them into the JS bundle.
      assetsInlineLimit: 0,
    },
  };
});
