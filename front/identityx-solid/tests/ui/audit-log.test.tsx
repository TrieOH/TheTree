import { cleanup, fireEvent, render, screen } from "@solidjs/testing-library";
import {
  createQueryClient,
  TanStackQueryProvider,
} from "@trieoh/front-core-solid";
import type { AuditEntry } from "@trieoh/identityx-api/schemas";
import { createSignal, flush } from "solid-js";
import { afterEach, expect, it } from "vitest";
import type { AuditLogFetcher } from "../../src/features/audit/api";
import { AuditLogSection } from "../../src/features/audit/ui/AuditLogSection";

afterEach(cleanup);

const button = (name: string) =>
  screen.getByRole<HTMLButtonElement>("button", { name });

it("turns the pages, and never shows one project's events in another", async () => {
  const [project, setProject] = createSignal("a");
  // The address tells which project and page a row is of.
  const fetcher: AuditLogFetcher = async ({ cursor }) => ({
    items: [
      {
        id: `${project()}${cursor ?? 1}`,
        action: "login",
        outcome: "success",
        ip: `${project()}${cursor ?? 1}`,
        occurred_at: "2026-01-01T00:00:00Z",
      } as unknown as AuditEntry,
    ],
    next_cursor: cursor ? null : "2",
  });
  render(() => (
    <TanStackQueryProvider client={createQueryClient()}>
      <AuditLogSection queryKey={["audit", project()]} fetcher={fetcher} />
    </TanStackQueryProvider>
  ));

  await screen.findByText("a1");
  expect(button("Previous").disabled).toBe(true);
  fireEvent.click(button("Next"));
  await screen.findByText("a2");
  expect(button("Next").disabled).toBe(true);
  fireEvent.click(button("Previous"));
  await screen.findByText("a1");

  setProject("b");
  flush();
  expect(screen.queryByText("a1")).toBeNull();
  await screen.findByText("b1");
});
