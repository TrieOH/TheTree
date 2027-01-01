import { existsSync, readdirSync } from "node:fs"
import { defineConfig } from "orval"

// The generated clients are framework-free on purpose: they expose plain
// `fetch`-based functions and types, so both the React and the Solid apps (and
// Workers/tests) can import them. Data-layer hooks live with each app's feature
// code, not here — see `tools/check-package-boundaries.mjs`.
// Every backend (a folder of api/ with an api-spec.yml, ADR-0025) that has a
// client package in lib/ts/<svc>, so a new backend needs no edit here.
const services = readdirSync("api").filter(
  (svc) => existsSync(`api/${svc}/api-spec.yml`) && existsSync(`lib/ts/${svc}/package.json`),
)

export default defineConfig(
  Object.fromEntries(
    services.map((svc) => [
      svc,
      {
        // the bundled spec (ts gen --spec-only), so the problem types come along
        input: { target: `api/${svc}/gen/api-spec.yml` },
        output: {
          target: `lib/ts/${svc}/client/endpoints.ts`,
          schemas: `lib/ts/${svc}/client/schemas`,
          client: "fetch",
          httpClient: "fetch",
          clean: true,
          // IDs the person picks (a group, an order) may have a "/" or a "?".
          urlEncodeParameters: true,
          override: {
            mutator: {
              path: "lib/ts/api-client/src/orval-mutator.ts",
              name: "customInstance",
            },
          },
        },
        // Drops type imports the generator emits but never uses — see the
        // script for why it is needed.
        hooks: {
          afterAllFilesWrite: ["bun tools/orval-prune-unused-imports.mjs"],
        },
      },
    ]),
  ),
)
