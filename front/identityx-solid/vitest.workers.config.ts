import { cloudflareTest } from "@cloudflare/vitest-plugin";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [
    cloudflareTest({
      remoteBindings: false,
      wrangler: { configPath: "./wrangler.jsonc" },
      miniflare: {
        // The release pipeline runs tests before building dist/client.
        assets: { directory: "./public", binding: "ASSETS" },
        // The API Worker isn't part of these tests; each one stubs its answers.
        serviceBindings: { IDENTITYX_API: () => new Response(null, { status: 502 }) },
        bindings: {
          AUTH_SESSION_PASSWORD: "identityx-test-session-password-32-chars",
          S3_ENDPOINT: "https://storage.example.org",
          S3_BUCKET: "identityx-test",
          S3_ACCESS_KEY_ID: "test-access-key",
          S3_SECRET_ACCESS_KEY: "test-secret-key",
          OTEL_EXPORTER_OTLP_ENDPOINT: "https://collector.example.org",
          OTEL_EXPORTER_OTLP_HEADERS: "Authorization=Bearer test",
          OTEL_EXPORTER_OTLP_PROTOCOL: "http/json",
        },
      },
    }),
  ],
  test: {
    include: ["tests/workers/**/*.test.ts"],
  },
});
