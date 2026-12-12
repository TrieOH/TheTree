import { cloudflare } from "@cloudflare/vite-plugin";
import solid from "@solidjs/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import Icons from "unplugin-icons/vite";
import { fileURLToPath } from "node:url";
import config from "./tsconfig.json" with { type: "json" };
import { defineConfig } from "vite";

export default defineConfig({
  resolve: {
    tsconfigPaths: true,
    // Tailwind's CSS resolver needs explicit aliases even with tsconfigPaths enabled.
    alias: Object.fromEntries(
      Object.entries(config.compilerOptions.paths)
        .filter(([name]) => name.endsWith(".css"))
        .map(([name, [path]]) => [
          name,
          fileURLToPath(new URL(path, import.meta.url)),
        ]),
    ),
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
