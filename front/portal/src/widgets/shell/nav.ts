import { SERVICES } from "@/features/catalog/services";

// The whole navigation: six sections in the top header, and the second header
// each one shows. The shell draws both from the current path, so a page can't
// lose its section's header, and every route has to belong to a section.

export type SectionId = "today" | "services" | "api" | "shipping" | "issues" | "docs";

export interface Section {
  id: SectionId;
  label: string;
  to: string;
}

export interface Tab {
  label: string;
  /** A path in the portal, or a full URL for a link that leaves it. */
  to: string;
  active: boolean;
}

export interface SectionTabs {
  /** What the section is made of. */
  start: readonly Tab[];
  /** Related places, on the right. */
  end: readonly Tab[];
}

const FIRST = SERVICES[0].id;

export const SECTIONS: readonly Section[] = [
  { id: "today", label: "Today", to: "/" },
  { id: "services", label: "Services", to: "/services" },
  { id: "api", label: "API", to: `/services/${FIRST}/api` },
  { id: "shipping", label: "Shipping", to: "/shipping" },
  { id: "issues", label: "Issues", to: "/issues" },
  { id: "docs", label: "Docs", to: "/docs/onboarding" },
];

export const isExternal = (to: string): boolean => to.startsWith("https://");

const clean = (path: string): string => path.replace(/\/+$/, "") || "/";

/** `/services/<service>/<rest>` or `/problems/<service>/<rest>`, taken apart. */
function parts(path: string): { root: string; name?: string; page?: string } {
  const [root = "", name, page] = clean(path).slice(1).split("/");
  return { root, name, page };
}

export function sectionOf(path: string): SectionId | null {
  const { root, page } = parts(path);
  switch (root) {
    case "":
      return "today";
    case "services":
      return page === "api" ? "api" : page === "docs" ? "docs" : "services";
    case "metrics":
    case "usage":
      return "services";
    case "problems":
      return "api";
    case "shipping":
    case "delivery":
      return "shipping";
    case "issues":
      return "issues";
    case "docs":
      return "docs";
    default:
      return null;
  }
}

const NONE: SectionTabs = { start: [], end: [] };

export function tabsOf(path: string): SectionTabs {
  const { root, name } = parts(path);
  const link = (label: string, to: string, active = false): Tab => ({ label, to, active });

  switch (sectionOf(path)) {
    case "services":
      return {
        start: [
          link("Map", "/services", root === "services" && !name),
          ...SERVICES.map((s) => link(s.name, `/services/${s.id}`, root === "services" && name === s.id)),
        ],
        end: [
          link("Plan usage", "/usage", root === "usage"),
          link("Side by side", "/metrics", root === "metrics"),
          link("Grafana", "https://trieoh.grafana.net/d/trieoh-services"),
        ],
      };
    case "api": {
      const problems = root === "problems";
      const service = SERVICES.find((s) => s.id === name)?.id ?? FIRST;
      return {
        start: SERVICES.map((s) => link(s.name, problems ? `/problems/${s.id}` : `/services/${s.id}/api`, name === s.id)),
        end: [
          link("Endpoints", `/services/${service}/api`, !problems),
          link("Errors", `/problems/${service}`, problems && name !== "shared"),
          link("Shared errors", "/problems/shared", problems && name === "shared"),
        ],
      };
    }
    case "shipping":
      return {
        start: [
          link("Releases", "/shipping", !name),
          link("How long it takes", "/shipping/time", name === "time"),
          link("Pull requests", "/shipping/pulls", name === "pulls"),
        ],
        end: [link("GitHub", "https://github.com/TrieOH/TheTree")],
      };
    case "issues":
      return {
        start: [link("Open", "/issues", name !== "closed"), link("Closed lately", "/issues/closed", name === "closed")],
        end: [link("Linear", "https://linear.app/trieoh/team/TRI/all")],
      };
    case "docs": {
      const at = (page: string) => root === "docs" && name === page;
      const kept = ["onboarding", "decisions", "incident-reports", "patch-notes"];
      return {
        start: [
          link("Onboarding", "/docs/onboarding", at("onboarding")),
          link("Decisions", "/docs/decisions", at("decisions")),
          link("Incidents", "/docs/incident-reports", at("incident-reports")),
          // Backend docs, runbooks and every service's own docs.
          link("Guides", "/docs/guides", !kept.some(at)),
          link("Patch notes", "/docs/patch-notes", at("patch-notes")),
        ],
        end: [],
      };
    }
    default:
      return NONE;
  }
}
