import { refOf, type ApiModel, type ApiOperation, type SchemaNode } from "@/features/api-reference/model";
import { SERVICES, type Service, type ServiceId } from "@/features/catalog/services";
import { docsIn, type DocLink } from "@/features/docs/catalog";
import { guideSets } from "@/features/docs/guides";
import type { Issue } from "@/features/issues/model";
import { ownerOf } from "@/features/issues/stats";
import { NOTES, productName, type NoteLink } from "@/features/patch-notes/model";
import { PROBLEM_SETS, problemsOf, setName, type ProblemDoc, type ProblemSet } from "@/features/problems/model";

// Everything the search can find, and what each thing leads to.

export type EntryKind = "endpoint" | "schema" | "error" | "decision" | "issue" | "onboarding" | "guide" | "note" | "incident" | "service";

/** In the order they're listed. */
export const KINDS: Record<EntryKind, string> = {
  endpoint: "Endpoints",
  schema: "Schemas",
  error: "Errors",
  decision: "Decisions",
  issue: "Issues",
  onboarding: "Onboarding",
  guide: "Guides",
  note: "Patch notes",
  incident: "Incidents",
  service: "Services",
};

export type Target = { to: string; hash?: string } | { href: string };

interface Base {
  id: string;
  label: string;
  /** What it is, in a few words. */
  sub: string;
  /** The words of its name. Typing one of them lists it under that word. */
  words: string[];
  /** Other words that find it. */
  also: string[];
  target: Target;
}

export type Entry = Base &
  (
    | { kind: "endpoint"; service: ServiceId; op: ApiOperation }
    | { kind: "schema"; service: ServiceId; node: SchemaNode }
    | { kind: "error"; set: ProblemSet; problem: ProblemDoc }
    | { kind: "decision" | "onboarding" | "incident"; doc: DocLink }
    | { kind: "guide"; summary?: string }
    | { kind: "issue"; issue: Issue }
    | { kind: "note"; note: NoteLink }
    | { kind: "service"; service: Service }
  );

export type EntryOf<K extends EntryKind> = Entry & { kind: K };

/** `ListAPIKeys`, `/api-keys/{id}` → their words, lowercase. */
export const wordsOf = (text: string): string[] =>
  text
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/([A-Z])([A-Z][a-z])/g, "$1 $2")
    .toLowerCase()
    .replace(/[^\p{L}\p{N} ]/gu, " ")
    .split(/\s+/)
    .filter(Boolean);

export interface Sources {
  apis: readonly { service: ServiceId; api: ApiModel | null }[];
  issues: readonly Issue[];
}

export interface SearchIndex {
  entries: readonly Entry[];
  /** What an entry leads to: an endpoint to its schemas and errors, an error to its endpoints. */
  related: (entry: Entry) => Entry[];
  find: (id: string) => Entry | undefined;
  /** The schema or error an endpoint of `service` means by this name. */
  schema: (service: ServiceId, name: string) => EntryOf<"schema"> | undefined;
  error: (service: ServiceId, slug: string) => EntryOf<"error"> | undefined;
}

/** Every component a schema names, however deep. */
function refsIn(node: SchemaNode | null | undefined): string[] {
  if (!node) return [];
  if ("ref" in node) return [node.ref];
  const inner = [
    ...Object.values(node.properties ?? {}),
    ...(node.items ? [node.items] : []),
    ...(typeof node.additionalProperties === "object" ? [node.additionalProperties] : []),
    ...(node.oneOf ?? []),
    ...(node.anyOf ?? []),
    ...(node.allOf ?? []),
  ];
  return inner.flatMap(refsIn);
}

export const sends = (op: ApiOperation): string | null => refOf(op.requestBody?.schema);
export const answers = (op: ApiOperation): string[] => [...new Set(op.responses.flatMap((response) => refOf(response.schema) ?? []))];

function entriesOf({ apis, issues }: Sources): Entry[] {
  const nameOf = (id: ServiceId) => SERVICES.find((service) => service.id === id)!.name;
  const onboarding = docsIn("onboarding");
  const number = (doc: DocLink) => doc.meta.number?.replace("ADR-", "") ?? "";
  const docTarget = (doc: DocLink): Target => ({ to: `/docs/${doc.category}/${doc.slug}` });

  return [
    ...apis.flatMap(({ service, api }) => [
      ...(api?.tags ?? []).flatMap((tag) =>
        tag.operations.map((op): Entry => ({
          kind: "endpoint",
          id: `endpoint:${service}:${op.id}`,
          label: op.summary,
          sub: `${op.method.toUpperCase()} ${op.path}, ${nameOf(service)}`,
          words: [...wordsOf(op.summary), ...wordsOf(op.path)],
          also: [service, "endpoint", op.method, ...wordsOf(tag.name)],
          target: { to: `/services/${service}/api`, hash: `op-${op.id}` },
          service,
          op,
        })),
      ),
      ...Object.entries(api?.schemas ?? {}).map(([name, node]): Entry => ({
        kind: "schema",
        id: `schema:${service}:${name}`,
        label: name,
        sub: `Schema, ${nameOf(service)}`,
        words: wordsOf(name),
        also: [name.toLowerCase(), service, "schema"],
        target: { to: `/services/${service}/api`, hash: `model-${name}` },
        service,
        node,
      })),
    ]),
    ...PROBLEM_SETS.flatMap((set) =>
      problemsOf(set).map((problem): Entry => ({
        kind: "error",
        id: `error:${set}:${problem.slug}`,
        label: problem.slug,
        sub: `Error ${problem.status}, ${set === "shared" ? "every service" : setName(set)}`,
        words: wordsOf(problem.slug),
        also: [String(problem.status), "error", set],
        target: { to: `/problems/${set}/${problem.slug}` },
        set,
        problem,
      })),
    ),
    ...docsIn("decisions").map((doc): Entry => ({
      kind: "decision",
      id: `decision:${doc.slug}`,
      label: doc.meta.title ?? doc.slug,
      sub: `Decision ${number(doc)}`,
      words: wordsOf(doc.meta.title ?? doc.slug),
      also: ["adr", "decision", number(doc)],
      target: docTarget(doc),
      doc,
    })),
    ...issues.map((issue): Entry => ({
      kind: "issue",
      id: `issue:${issue.id}`,
      label: issue.title,
      sub: `Issue ${issue.identifier}, ${ownerOf(issue).name}`,
      words: wordsOf(issue.title),
      also: [...wordsOf(issue.identifier), "issue", ownerOf(issue).name.toLowerCase()],
      target: { href: issue.url ?? "https://linear.app/trieoh" },
      issue,
    })),
    ...onboarding.map((doc, i): Entry => ({
      kind: "onboarding",
      id: `onboarding:${doc.slug}`,
      label: doc.meta.title ?? doc.slug,
      sub: `Onboarding, ${i + 1} of ${onboarding.length}`,
      words: wordsOf(doc.meta.title ?? doc.slug),
      also: ["onboarding", "docs"],
      target: docTarget(doc),
      doc,
    })),
    ...guideSets().flatMap((set) =>
      set.groups.flatMap((group) =>
        group.pages.map((page): Entry => ({
          kind: "guide",
          id: `guide:${page.href}`,
          label: page.title,
          sub: `Guide, ${set.title}`,
          words: wordsOf(page.title),
          also: ["guide", "docs"],
          target: { to: page.href },
          summary: page.summary,
        })),
      ),
    ),
    ...NOTES.map(({ load: _load, ...note }): Entry => ({
      kind: "note",
      id: `note:${note.product}:${note.slug}`,
      label: note.title,
      sub: `Patch note, ${productName(note.product)}`,
      words: wordsOf(note.title),
      also: ["patch", "note", note.product],
      target: { to: `/docs/patch-notes/${note.product}/${note.slug}` },
      note,
    })),
    ...docsIn("incident-reports").map((doc): Entry => ({
      kind: "incident",
      id: `incident:${doc.slug}`,
      label: doc.meta.title ?? doc.slug,
      sub: `Incident, ${doc.meta.date ?? ""}`,
      words: wordsOf(doc.meta.title ?? doc.slug),
      also: ["incident"],
      target: docTarget(doc),
      doc,
    })),
    ...SERVICES.map((service): Entry => ({
      kind: "service",
      id: `service:${service.id}`,
      label: service.name,
      sub: "Service",
      words: [service.id],
      also: ["service"],
      target: { to: `/services/${service.id}` },
      service,
    })),
  ];
}

export function buildIndex(sources: Sources): SearchIndex {
  const entries = entriesOf(sources);
  const byId = new Map(entries.map((entry) => [entry.id, entry]));
  const find = (id: string) => byId.get(id);
  const schema = (service: ServiceId, name: string) => find(`schema:${service}:${name}`) as EntryOf<"schema"> | undefined;
  // A service's own error wins over the shared one of the same name.
  const error = (service: ServiceId, slug: string) =>
    (find(`error:${service}:${slug}`) ?? find(`error:shared:${slug}`)) as EntryOf<"error"> | undefined;

  const forward = (entry: Entry): (Entry | undefined)[] => {
    switch (entry.kind) {
      case "endpoint":
        return [
          ...[sends(entry.op), ...answers(entry.op)].map((name) => (name ? schema(entry.service, name) : undefined)),
          ...entry.op.problems.map((slug) => error(entry.service, slug)),
        ];
      case "schema":
        return refsIn(entry.node).map((name) => schema(entry.service, name));
      case "decision": {
        const { supersedes = [], superseded_by, amends = [], amended_by = [] } = entry.doc.meta;
        return [...supersedes, superseded_by, ...amends, ...amended_by].map((id) => id && find(`decision:${id.toLowerCase()}`)) as Entry[];
      }
      case "service":
        return entries.filter((other) =>
          other.kind === "issue"
            ? other.issue.service === entry.service.id
            : other.kind === "error"
              ? other.set === entry.service.id
              : (other.kind === "endpoint" || other.kind === "schema") && other.service === entry.service.id,
        );
      default:
        return [];
    }
  };

  // Which endpoints use each schema and error, worked out once.
  const usedBy = new Map<string, Entry[]>();
  for (const entry of entries) {
    if (entry.kind !== "endpoint") continue;
    for (const used of new Set(forward(entry))) if (used) usedBy.set(used.id, [...(usedBy.get(used.id) ?? []), entry]);
  }

  const related = (entry: Entry): Entry[] => {
    const found = new Set([...(usedBy.get(entry.id) ?? []), ...forward(entry)]);
    found.delete(entry);
    found.delete(undefined);
    return [...found] as Entry[];
  };

  return { entries, related, find, schema, error };
}
