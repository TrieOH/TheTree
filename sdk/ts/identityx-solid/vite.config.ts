import Icons from "unplugin-icons/vite";
import { defineConfig } from "vite";
import solid from "@solidjs/vite-plugin";

import manifest from "./package.json" with { type: "json" };

export default defineConfig({
  plugins: [Icons({ compiler: "solid" }), solid()],
  build: {
    lib: {
      entry: "src/index.ts",
      formats: ["es", "cjs"],
      fileName: (format) =>
        format === "es" ? "esm/index.js" : "cjs/index.cjs",
    },
    rollupOptions: {
      // Bundle the private UI controls, but share their public utilities with the host.
      external: [
        ...Object.keys(manifest.peerDependencies),
        ...Object.keys(manifest.dependencies),
      ],
    },
  },
});
