import { cleanup, render, screen } from "@solidjs/testing-library";
import { afterEach, expect, it } from "vitest";
import { AdminEmptyState } from "@/features/admin/shell/AdminEmptyState";

afterEach(cleanup);

it("announces the empty admin list and offers its primary action", () => {
  render(() => (
    <AdminEmptyState
      title="No projects yet"
      description="Create a project to get started."
      action={<button type="button">Create project</button>}
    />
  ));

  expect(screen.getByRole("status").textContent).toContain("No projects yet");
  expect(screen.getByRole("button", { name: "Create project" })).toBeTruthy();
});
