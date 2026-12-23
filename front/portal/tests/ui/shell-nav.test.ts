import { describe, expect, it } from "vitest";
import { SERVICES } from "../../src/features/catalog/services";
import { SECTIONS, sectionOf, tabsOf } from "../../src/widgets/shell/nav";

const open = (path: string) => {
  const { start, end } = tabsOf(path);
  return [...start, ...end].filter((tab) => tab.active).map((tab) => tab.label);
};

describe("portal navigation", () => {
  it("opens each section on a page of that section", () => {
    for (const section of SECTIONS) expect(sectionOf(section.to)).toBe(section.id);
  });

  it("finds the section of every kind of page", () => {
    expect(sectionOf("/services/payssage")).toBe("services");
    expect(sectionOf("/services/payssage/")).toBe("services");
    expect(sectionOf("/services/payssage/api")).toBe("api");
    expect(sectionOf("/services/payssage/docs/concepts")).toBe("docs");
    expect(sectionOf("/problems/shared/rate-limited")).toBe("api");
    expect(sectionOf("/metrics")).toBe("services");
    expect(sectionOf("/docs/decisions/adr-0036")).toBe("docs");
    expect(sectionOf("/nowhere")).toBeNull();
  });

  it("keeps the services header, with every service, on each of its pages", () => {
    const names = ["Map", ...SERVICES.map((service) => service.name)];
    for (const path of ["/services", ...SERVICES.map((service) => `/services/${service.id}`), "/usage", "/metrics"]) {
      expect(tabsOf(path).start.map((tab) => tab.label)).toEqual(names);
      expect(open(path)).toHaveLength(1);
    }
  });

  it("stays on the same service between endpoints and errors", () => {
    expect(open("/services/univents/api")).toEqual(["Univents", "Endpoints"]);
    expect(tabsOf("/services/univents/api").end.map((tab) => tab.to)).toContain("/problems/univents");
    expect(open("/problems/univents/not-found")).toEqual(["Univents", "Errors"]);
    expect(open("/problems/shared")).toEqual(["Shared errors"]);
  });

  it("marks one docs tab, with everything that helps you do a thing under Guides", () => {
    expect(open("/docs/decisions/adr-0036")).toEqual(["Decisions"]);
    expect(open("/docs/patch-notes/identityx/faster-project-creation")).toEqual(["Patch notes"]);
    for (const path of ["/docs/guides", "/docs/backend/errors", "/docs/runbooks/deploy", "/services/identityx/docs/concepts"]) {
      expect(open(path)).toEqual(["Guides"]);
    }
  });
});
