import { cleanup, render, screen } from "@solidjs/testing-library";
import { afterEach, expect, it, vi } from "vitest";
import { TanStackQueryProvider } from "@trieoh/front-core-solid";
import { listEventMembers } from "@trieoh/univents-api";
import { Route } from "@/routes/admin/events/$eventId/members/index";
import { appQueryClient } from "@/shared/lib/query-client";

vi.mock("@trieoh/univents-api", async (original) => ({
  ...(await original<typeof import("@trieoh/univents-api")>()),
  listEventMembers: vi.fn(),
}));

afterEach(() => {
  cleanup();
  appQueryClient.clear();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it("shows the members' emails, asking for them by event", async () => {
  const member = {
    id: "member-1", event_id: "event-1", user_id: "user-1", role: "staff" as const,
    created_at: "2026-03-10T12:00:00.000Z", updated_at: null, deleted_at: null,
  };
  vi.mocked(listEventMembers).mockResolvedValue({
    status: 200, data: { items: [member] }, headers: new Headers(),
  });
  const fetch = vi.fn(async (_url: string, _init: RequestInit) =>
    Response.json({ "user-1": { email: "maria@example.com", pfp_url: null } }));
  vi.stubGlobal("fetch", fetch);
  vi.spyOn(Route, "useParams").mockReturnValue((() => ({ eventId: "event-1" })) as never);

  const Members = Route.options.component!;
  render(() => (
    <TanStackQueryProvider client={appQueryClient}><Members /></TanStackQueryProvider>
  ));

  expect(await screen.findByText("maria@example.com")).toBeInTheDocument();
  const lookups = fetch.mock.calls.filter(([url]) => url === "/api/actors/emails");
  expect(lookups).toHaveLength(1);
  expect(JSON.parse(String(lookups[0][1].body))).toEqual({ eventId: "event-1" });
});
