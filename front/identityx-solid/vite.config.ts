import { cloudflare } from "@cloudflare/vite-plugin";
import solid from "@solidjs/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import Icons from "unplugin-icons/vite";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

// Keep CSS resolution in sync with the local SDK path in tsconfig.json.
const sdkStyles = fileURLToPath(
  new URL("../../sdk/ts/identityx-solid/sources.css", import.meta.url),
);

export default defineConfig({
  resolve: {
    tsconfigPaths: true,
    alias: { "@trieoh/identityx-sdk-ts-solid/sources.css": sdkStyles },
  },
  plugins: [
    cloudflare(),
    tailwindcss(),
    Icons({ compiler: "solid" }),
    tanstackRouter({ target: "solid", autoCodeSplitting: true }),
    solid({ start: true, diagnostics: true }),
  ],
  server: { port: 3000, strictPort: true },
  preview: { port: 3000, strictPort: true },
  build: { target: "esnext", assetsInlineLimit: 0 },
});
