#!/usr/bin/env bun
/**
 * pack-sdk.ts DIR [DEST]: packs a TS SDK for npm the way pnpm did.
 *
 * `bun pm pack` resolves `workspace:` and `catalog:` versions, but it ships
 * package.json as written, so `publishConfig.exports` (dist/) would never
 * replace `exports` (src/, for live editing in the workspace). This moves
 * every publishConfig field except npm's registry settings to the top level,
 * packs into DEST (default /tmp), then puts package.json back.
 *
 *   bun tools/pack-sdk.ts sdk/ts/identityx-solid
 *   npm publish /tmp/trieoh-identityx-sdk-ts-solid-0.18.0.tgz --access public
 */
import { $ } from "bun";
import { join, resolve } from "node:path";

const [dir, dest = "/tmp"] = process.argv.slice(2);
if (!dir) {
  console.error("usage: bun tools/pack-sdk.ts DIR [DEST]");
  process.exit(2);
}

// npm reads these from publishConfig when publishing; they aren't manifest fields
const REGISTRY_KEYS = new Set(["access", "registry", "tag", "provenance"]);

const file = join(dir, "package.json");
const original = await Bun.file(file).text();
const { publishConfig = {}, ...manifest } = JSON.parse(original);

const registry: Record<string, unknown> = {};
for (const [key, value] of Object.entries(publishConfig)) {
  if (REGISTRY_KEYS.has(key)) registry[key] = value;
  else manifest[key] = value;
}
if (Object.keys(registry).length > 0) manifest.publishConfig = registry;

await Bun.write(file, `${JSON.stringify(manifest, null, 2)}\n`);
try {
  await $`bun pm pack --destination ${resolve(dest)}`.cwd(dir);
} finally {
  await Bun.write(file, original);
}
