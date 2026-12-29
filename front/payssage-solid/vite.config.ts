import { cloudflare } from "@cloudflare/vite-plugin";
import { loadWranglerVars } from "@trieoh/front-core/vite/wrangler-vars";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import { defineConfig } from "vite";
import solid from "@solidjs/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import Icons from "unplugin-icons/vite";

export default defineConfig(({ command, mode }) => {
  loadWranglerVars(command);
  return {
    resolve: { tsconfigPaths: true },
    plugins: [
      ...(mode === "test" ? [] : [cloudflare({ remoteBindings: process.env.PAYSSAGE_REMOTE_AI === "true" })]),
      tailwindcss(),
      Icons({ compiler: "solid" }),
      tanstackRouter({ target: "solid", autoCodeSplitting: true }),
      solid({ start: true, diagnostics: true }),
    ],
    server: { port: 3002, strictPort: true },
    preview: { port: 3002, strictPort: true },
    build: { target: "esnext" },
  };
});
