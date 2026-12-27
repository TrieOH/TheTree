import { cleanup, fireEvent, render, screen, waitFor } from "@solidjs/testing-library";
import { QueryClient, TanStackQueryProvider } from "@trieoh/front-core-solid";
import type { Organization } from "@trieoh/identityx-api/schemas";
import { afterEach, expect, it, vi } from "vitest";
import { organizationKeys } from "@/features/organizations/api";
import { OrganizationSettingsPage } from "@/features/organizations/ui/OrganizationSettingsPage";

const listAudit = vi.hoisted(() => vi.fn());
vi.mock("@trieoh/identityx-api", () => ({ listOrganizationAuditLog: listAudit }));
vi.mock("@/features/organizations/ui/OrganizationSettings", () => ({
  OrganizationSettings: () => <input aria-label="Draft" />,
}));

const org: Organization = {
  id: "org-1",
  owner_id: "owner",
  name: "Acme",
  slug: "acme",
  visibility: "private",
  pfp_url: null,
  metadata: null,
  created_at: "2026-01-01",
  deleted_at: null,
};

function renderSettings(role: string) {
  const client = new QueryClient({
    defaultOptions: { queries: { staleTime: Infinity, retry: false } },
  });
  client.setQueryData(organizationKeys.lists(), [
    { id: "other", role: "owner" },
    { id: org.id, role },
  ]);
  render(() => (
    <TanStackQueryProvider client={client}>
      <OrganizationSettingsPage org={org} />
    </TanStackQueryProvider>
  ));
}

afterEach(() => {
  cleanup();
  listAudit.mockReset();
});

it.each(["owner", "admin"])("loads organization events on demand for %s and keeps drafts", async (role) => {
  listAudit
    .mockResolvedValueOnce({ status: 200, data: { items: [], next_cursor: "page2" } })
    .mockResolvedValueOnce({ status: 200, data: { items: [], next_cursor: null } });
  renderSettings(role);
  const draft = screen.getByLabelText<HTMLInputElement>("Draft");
  draft.value = "Unsaved";
  expect(listAudit).not.toHaveBeenCalled();
  await fireEvent.click(screen.getByText("Audit log"));
  await fireEvent.click(await screen.findByText("Next"));
  await waitFor(() => expect(listAudit).toHaveBeenCalledWith(org.id, { cursor: "page2" }));
  await fireEvent.click(screen.getByText("General"));
  expect(screen.getByLabelText<HTMLInputElement>("Draft").value).toBe("Unsaved");
});

it("does not expose the audit log to an owner of a different organization", () => {
  renderSettings("member");
  expect(screen.getByText(/Only organization administrators/)).toBeTruthy();
  expect(screen.queryByText("Audit log")).toBeNull();
  expect(listAudit).not.toHaveBeenCalled();
});
