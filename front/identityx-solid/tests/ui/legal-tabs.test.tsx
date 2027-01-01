import { cleanup, fireEvent, render, screen } from "@solidjs/testing-library";
import { afterEach, expect, it, vi } from "vitest";
import { ProjectTosPage } from "@/features/tos/ui/ProjectTosPage";

const data = vi.hoisted(() => vi.fn());
vi.mock("@trieoh/front-core-solid", async (original) => ({
  ...(await original<typeof import("@trieoh/front-core-solid")>()),
  useQuery: (options: () => { queryKey: unknown[] }) => () => ({
    data: data(options().queryKey[2]),
    isPending: false,
    isError: false,
  }),
}));

afterEach(cleanup);

it("loads acceptances only on demand and preserves the live version badge", async () => {
  data.mockImplementation((key) => {
    if (key === "getProjectLegalDocument") return { version: "1", content: "Terms" };
    if (key === "listProjectLegalDocumentVersions") return [{
      version: "1", change: "minor", summary: "First revision",
      published_at: "2026-01-01", effective_at: "2026-01-01",
    }];
    if (key === "listProjectLegalAcceptances") return [];
    return null;
  });
  render(() => <ProjectTosPage projectId="p" />);
  await fireEvent.click(screen.getByText("Versions"));
  expect(screen.getByText("First revision")).toBeTruthy();
  expect(screen.getByText("Live")).toBeTruthy();
  expect(data).not.toHaveBeenCalledWith("listProjectLegalAcceptances");
  await fireEvent.click(screen.getByText("Acceptances"));
  expect(screen.getByText("No acceptances yet")).toBeTruthy();
  expect(screen.getByText("Export CSV")).toBeTruthy();
});
