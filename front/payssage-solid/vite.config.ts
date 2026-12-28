import { tanstackRouter } from "@tanstack/router-plugin/vite";
import { defineConfig } from "vite";
import solid from "@solidjs/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import Icons from "unplugin-icons/vite";

export default defineConfig({
  resolve: { tsconfigPaths: true },
  plugins: [
    tailwindcss(),
    Icons({ compiler: "solid" }),
    tanstackRouter({ target: "solid", autoCodeSplitting: true }),
    solid({ start: true, diagnostics: true }),
  ],
  server: { port: 3002, strictPort: true },
  preview: { port: 3002, strictPort: true },
  build: { target: "esnext" },
});
