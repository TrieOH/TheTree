import { SERVICES, SHARED_COLOR, type ServiceId } from "@/features/catalog/services";
import { docsIn } from "./catalog";
import { groupsOf, serviceDocs, type Audience, type DocGroup } from "./service-docs";

// Guides: everything written to help someone do a thing, wherever its file
// lives, sorted by what they want to do.

export interface GuidePage {
  title: string;
  summary?: string;
  href: string;
}

export interface GuideSet {
  id: string;
  /** What you want to do. */
  title: string;
  says: string;
  color: string;
  /** In reading order; a group without a name comes with no heading. */
  groups: { name: string; pages: GuidePage[] }[];
}

const pagesOf = (group: DocGroup): GuidePage[] =>
  group.docs.map((doc) => ({
    title: doc.meta.title ?? doc.slug,
    summary: doc.meta.summary,
    href: `/services/${doc.service}/docs/${doc.slug}`,
  }));

const category = (id: "backend" | "runbooks"): GuidePage[] =>
  docsIn(id).map((doc) => ({ title: doc.meta.title ?? doc.slug, summary: doc.meta.summary, href: `/docs/${id}/${doc.slug}` }));

/** One service's guides: how to use it, and how to change it. */
export function serviceGuides(id: ServiceId): GuideSet[] {
  const { name, color } = SERVICES.find((service) => service.id === id)!;
  const set = (audience: Audience, title: string, says: string): GuideSet => ({
    id: `${id}-${audience}`,
    title,
    says,
    color,
    groups: groupsOf(id, audience).map((group) => ({ name: group.name, pages: pagesOf(group) })),
  });
  return [
    set("consumer", `Use ${name} in an app`, "For apps and services that call it."),
    set("maintainer", `Change ${name} itself`, "How it works inside, and how to run it."),
  ].filter((guide) => guide.groups.length > 0);
}

export function guideSets(): GuideSet[] {
  return [
    {
      id: "backend",
      title: "Work on any backend",
      says: "How our Go APIs are built, from the first line to adding a feature.",
      color: SHARED_COLOR,
      groups: [{ name: "", pages: category("backend") }],
    },
    {
      id: "runbooks",
      title: "Keep things running",
      says: "How to deploy, roll back and fix the usual things.",
      color: SHARED_COLOR,
      groups: [{ name: "", pages: category("runbooks") }],
    },
    ...SERVICES.flatMap((service) => serviceGuides(service.id)),
  ].filter((guide) => pageCount(guide) > 0);
}

export const pageCount = (guide: GuideSet): number => guide.groups.reduce((sum, group) => sum + group.pages.length, 0);

/** What nobody has written yet, as a sentence; null when there's something about everything. */
export function unwritten(): string | null {
  const names = SERVICES.filter((service) => serviceDocs(service.id).length === 0).map((service) => service.name);
  const list = names.length > 1 ? `${names.slice(0, -1).join(", ")} or ${names.at(-1)}` : names[0];
  const runbooks = docsIn("runbooks").length === 0;
  if (!list) return runbooks ? "There are no runbooks yet." : null;
  return `Nobody has written guides for ${list} yet${runbooks ? ", and there are no runbooks" : ""}.`;
}
