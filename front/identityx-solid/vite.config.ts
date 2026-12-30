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
      tanstackRouter({
        target: "solid",
        autoCodeSplitting: true,
        codeSplittingOptions: {
          // Load each admin page and its data dependencies in the same request.
          splitBehavior: ({ routeId }) => routeId.startsWith("/admin/")
            ? [["loader", "component"], ["errorComponent"], ["notFoundComponent"]]
            : undefined,
        },
      }),
      solid({ start: true, diagnostics: true }),
    ],
    server: { port: 3000, strictPort: true },
    preview: { port: 3000, strictPort: true },
    test: {
      environment: "jsdom",
      include: ["tests/ui/**/*.test.{ts,tsx}"],
    },
    build: {
      target: "esnext",
      assetsInlineLimit: 0,
      // A release sends these to PostHog, so a crash shows our files and lines,
      // and deletes them before the site ships (.github/actions/front/crash-maps).
      sourcemap: process.env.CRASH_MAPS === "true" ? "hidden" : false,
    },
  };
});
