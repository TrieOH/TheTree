import { existsSync, readFileSync, readdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { Plugin } from "vite";
import { parse } from "yaml";

// `virtual:problems`: the RFC 9457 problems (ADR-0019) every service shares,
// from api/problems.yml, and each service's own, from api/<svc>/problems.yml
// and its features' spec.yml (ADR-0021), read at build time so the pages
// ship JSON, not a YAML parser. A problem writes its slug and title only when
// its name doesn't say them (ADR-0022), so both come from the bundled specs.

const SERVICES = ["identityx", "payssage", "univents", "informd", "wspr"] as const;
const ID = "virtual:problems";
const RESOLVED = `\0${ID}`;
const api = (path: string) => fileURLToPath(new URL(`../../../api/${path}`, import.meta.url));

export interface ProblemMember {
  name: string;
  /** JSON Schema type: string, integer, array… */
  type: string;
  description: string;
  example?: unknown;
}

export interface ProblemDoc {
  slug: string;
  status: number;
  title: string;
  description: string;
  /**
   * The detail it answers with, from x-problem's detail: fixed for a named
   * error, a template over the members ({provider}) for a typed one.
   * Problems whose detail comes from a hand-written error have none.
   */
  detail?: string;
  /** Extension members the problem adds to the standard ones. */
  members: ProblemMember[];
}

export type ProblemSet = "shared" | (typeof SERVICES)[number];

interface Property {
  type?: string;
  description?: string;
  example?: unknown;
  $ref?: string;
}

interface Schema {
  "x-problem"?: { slug?: string; status: number; title?: string; description?: string; detail?: string };
  properties?: Record<string, Property>;
}

/** A service's problem files: its problems.yml, then each feature's spec.yml. */
function filesOf(svc: (typeof SERVICES)[number]): string[] {
  const features = api(`${svc}/internal/features`);
  const specs = readdirSync(features, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => `${features}/${entry.name}/spec.yml`)
    .filter((file) => existsSync(file))
    .sort();
  return [api(`${svc}/problems.yml`), ...specs];
}

const schemasIn = (file: string) =>
  Object.entries(
    (parse(readFileSync(file, "utf8")) as { components?: { schemas?: Record<string, Schema> } }).components?.schemas ?? {},
  );

const bundleOf = (svc: (typeof SERVICES)[number]) => api(`${svc}/api-spec.gen.yml`);

type Names = ReadonlyMap<string, { slug: string; title: string }>;

/** The slug and title of each problem in a service's bundled spec, by its name. */
function namesOf(svc: (typeof SERVICES)[number]): Names {
  const file = bundleOf(svc);
  if (!existsSync(file)) throw new Error(`${svc} has no api-spec.gen.yml: run \`just gen-ts\``);
  return new Map(
    schemasIn(file).flatMap(([name, schema]) => {
      const { slug, title } = schema["x-problem"] ?? {};
      return slug && title ? [[name.replace(/Problem$/, ""), { slug, title }] as const] : [];
    }),
  );
}

function problemsIn(files: readonly string[], names: Names): ProblemDoc[] {
  return files
    .flatMap(schemasIn)
    .filter(([, schema]) => schema["x-problem"])
    .map(([name, schema]) => ({
      ...names.get(name)!,
      status: schema["x-problem"]!.status,
      description: schema["x-problem"]!.description ?? "",
      ...(schema["x-problem"]!.detail ? { detail: schema["x-problem"]!.detail } : {}),
      members: Object.entries(schema.properties ?? {}).map(([name, property]) => ({
        name,
        type: property.type ?? (property.$ref ? "object" : "string"),
        description: property.description ?? "",
        ...(property.example === undefined ? {} : { example: property.example }),
      })),
    }))
    .sort((a, b) => a.status - b.status || a.slug.localeCompare(b.slug));
}

export function problems(): Plugin {
  return {
    name: "portal:problems",
    resolveId: (id) => (id === ID ? RESOLVED : undefined),
    load(id) {
      if (id !== RESOLVED) return undefined;
      const shared = [api("problems.yml")];
      const own = Object.fromEntries(SERVICES.map((svc) => [svc, filesOf(svc)]));
      const bundles = SERVICES.map(bundleOf);
      for (const file of [...shared, ...Object.values(own).flat(), ...bundles]) this.addWatchFile(file);
      const names = Object.fromEntries(SERVICES.map((svc) => [svc, namesOf(svc)]));
      const sets: Record<ProblemSet, ProblemDoc[]> = {
        shared: problemsIn(shared, names[SERVICES[0]]), // every bundle has them
        ...(Object.fromEntries(SERVICES.map((svc) => [svc, problemsIn(own[svc], names[svc])])) as Record<
          (typeof SERVICES)[number],
          ProblemDoc[]
        >),
      };
      return `export default ${JSON.stringify(sets)};`;
    },
  };
}
