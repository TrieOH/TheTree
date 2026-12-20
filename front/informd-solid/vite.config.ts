import { tanstackRouter } from "@tanstack/router-plugin/vite";
import { defineConfig } from "vite";
import solid from "@solidjs/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import Icons from "unplugin-icons/vite";
import { cloudflare } from "@cloudflare/vite-plugin";
import { loadWranglerVars } from "@trieoh/front-core/vite/wrangler-vars";

export default defineConfig(({ command }) => {
  // production VITE_* config comes from wrangler.jsonc vars
  loadWranglerVars(command);

  return {
    resolve: { tsconfigPaths: true },

    // Turnkey client mode: no index.html and no mount file. The plugin
    // generates the entries around src/App.tsx, wrapped in src/Document.tsx.
    // `vite build` prerenders the shell into dist/client/index.html.
    plugins: [
      cloudflare(),
      tailwindcss(),
      Icons({ compiler: "solid" }),
      // Generates src/routeTree.gen.ts. Must be registered before solid().
      tanstackRouter({ target: "solid", autoCodeSplitting: true }),
      solid({ start: true, diagnostics: true }),
    ],
    server: { port: 3007, strictPort: true },
    preview: { port: 3007, strictPort: true },
    build: {
      target: "esnext",
      assetsInlineLimit: 0,
    },
  };
});
