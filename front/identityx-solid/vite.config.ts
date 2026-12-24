import { cloudflare } from "@cloudflare/vite-plugin";
import solid from "@solidjs/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import { loadWranglerVars } from "@trieoh/front-core/vite/wrangler-vars";
import Icons from "unplugin-icons/vite";
import { defineConfig } from "vitest/config";

export default defineConfig(({ command, mode }) => {
  loadWranglerVars(command);

  return {
    resolve: { tsconfigPaths: true },
    plugins: [
      ...(mode === "test" ? [] : [cloudflare()]),
      tailwindcss(),
      Icons({ compiler: "solid" }),
      tanstackRouter({ target: "solid", autoCodeSplitting: true }),
      solid({ start: true, diagnostics: true }),
    ],
    server: { port: 3000, strictPort: true },
    preview: { port: 3000, strictPort: true },
    test: {
      environment: "jsdom",
      include: ["tests/ui/**/*.test.{ts,tsx}"],
    },
    build: { target: "esnext", assetsInlineLimit: 0 },
  };
});
