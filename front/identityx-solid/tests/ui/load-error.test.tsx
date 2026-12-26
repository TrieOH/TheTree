import { cleanup, fireEvent, render, screen } from "@solidjs/testing-library";
import { afterEach, expect, it, vi } from "vitest";
import { LoadError } from "@/features/admin/shell/LoadError";

afterEach(cleanup);

it("says what failed and lets the person try again", () => {
  const retry = vi.fn();
  render(() => (
    <LoadError what="events" error={{ code: 500 }} onRetry={retry} />
  ));

  expect(screen.getByRole("alert").textContent).toContain(
    "Could not load events",
  );
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(retry).toHaveBeenCalledOnce();
});

it.each([
  [403, "Only owners can see this.", "Only owners can see this."],
  [404, "Not Found", "don't have access"],
])(
  "gives the reason of a %i without offering a retry that can't work",
  (code, message, reason) => {
    render(() => (
      <LoadError what="events" error={{ code, message }} onRetry={() => {}} />
    ));

    expect(screen.getByRole("alert").textContent).toContain(reason);
    expect(screen.queryByRole("button")).toBeNull();
  },
);
