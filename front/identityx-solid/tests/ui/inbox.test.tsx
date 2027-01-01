import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@solidjs/testing-library";
import { TanStackQueryProvider } from "@trieoh/front-core-solid";
import type { Notification } from "@trieoh/identityx-api/schemas";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { Inbox } from "@/features/admin/shell/Inbox";
import { appQueryClient } from "@/shared/lib/query-client";

const api = vi.hoisted(() => ({
  listMyNotifications: vi.fn(),
  markNotificationRead: vi.fn(),
  markAllNotificationsRead: vi.fn(),
  acceptInvitation: vi.fn(),
  declineInvitation: vi.fn(),
  acceptTransfer: vi.fn(),
  declineTransfer: vi.fn(),
}));
vi.mock("@trieoh/identityx-api", async (original) => ({
  ...(await original<object>()),
  ...api,
}));

const notification = (id: string, changes: Partial<Notification>) =>
  ({
    id,
    kind: "project_banned",
    reference_id: null,
    payload: {},
    created_at: "2026-11-20T14:30:00Z",
    read_at: null,
    ...changes,
  }) as Notification;
const transfer = (status: string) =>
  notification("n1", {
    kind: "ownership_transfer",
    payload: { transfer_id: "t1", status, target_name: "Acme", role: "owner" },
  });
const answersWith = (items: Notification[], unread_count = items.length) =>
  api.listMyNotifications.mockResolvedValue({
    status: 200,
    data: { items, unread_count },
  });
const open = async (name: string) => {
  render(() => (
    <TanStackQueryProvider client={appQueryClient}>
      <Inbox />
    </TanStackQueryProvider>
  ));
  fireEvent.click(await screen.findByRole("button", { name }));
};

beforeEach(() => {
  vi.resetAllMocks();
  appQueryClient.clear();
});
afterEach(cleanup);
// Without a layout, the open popover counts as hidden here.

it("answers a transfer, and only while it waits for one", async () => {
  answersWith([transfer("pending"), notification("n2", {})]);
  api.declineTransfer.mockResolvedValue({ status: 204 });
  await open("Notifications (2 unread)");

  const [first, second] = await screen.findAllByRole("article", { hidden: true });
  expect(first.textContent).toContain("Ownership transfer request");
  expect(first.textContent).toContain("Acme · Owner");
  expect(second.textContent).toContain("Project banned");
  expect(screen.getAllByRole("button", { name: "Decline", hidden: true })).toHaveLength(1);

  answersWith([transfer("declined"), notification("n2", {})]);
  fireEvent.click(screen.getByRole("button", { name: "Decline", hidden: true }));
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Decline", hidden: true })).toBeNull(),
  );
  expect(api.declineTransfer).toHaveBeenCalledWith("t1");
  // The rest of the list was not drawn again.
  expect(screen.getAllByRole("article", { hidden: true })[1]).toBe(second);
});

it("pages ten at a time and says why it could not load", async () => {
  answersWith(
    Array.from({ length: 10 }, (_, index) => notification(`n${index}`, {})),
    12,
  );
  await open("Notifications (12 unread)");
  const next = await screen.findByRole("button", { name: "Next", hidden: true });
  expect(
    screen.getByRole("button", { name: "Previous", hidden: true }).hasAttribute("disabled"),
  ).toBe(true);

  api.listMyNotifications.mockRejectedValue({
    code: 403,
    message: "Only owners can see this.",
  });
  fireEvent.click(next);
  expect((await screen.findByRole("alert", { hidden: true })).textContent).toContain(
    "Only owners can see this.",
  );
  expect(api.listMyNotifications).toHaveBeenLastCalledWith(
    {
      offset: 10,
      limit: 10,
    },
    expect.objectContaining({ signal: expect.any(AbortSignal) }),
  );
});
