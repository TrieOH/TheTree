import { cleanup, render, screen } from "@solidjs/testing-library";
import { afterEach, expect, it, vi } from "vitest";
import { AccountGate } from "@trieoh/front-core-solid";
import { watchLegalDeadlines } from "@trieoh/front-core/auth/bff/client";

const { status, profile } = vi.hoisted(() => ({
  status: vi.fn(),
  profile: { id: "person", legal_acceptance_due: "2020-01-01T00:00:00Z" },
}));

vi.mock("@trieoh/identityx-api", async (original) => ({
  ...(await original<object>()),
  getMyLegalDocuments: status,
}));
vi.mock("@trieoh/identityx-sdk-ts-solid", async (original) => ({
  ...(await original<object>()),
  useAuth: () => ({
    isAuthenticated: () => true,
    auth: { profile: () => profile },
  }),
}));

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  status.mockReset();
});

it("keeps the banner until IdentityX confirms a block and removes the block on recheck", async () => {
  const reply = (blocked: boolean) => ({
    status: 200,
    data: {
      blocked,
      items: [
        {
          kind: "terms",
          needs_acceptance: true,
          current_version: "1",
          deadline: profile.legal_acceptance_due,
        },
      ],
    },
  });
  status
    .mockResolvedValueOnce(reply(false))
    .mockResolvedValueOnce(reply(true))
    .mockResolvedValueOnce(reply(false));
  render(() => (
    <AccountGate locale="pt">
      <div>Workspace</div>
    </AccountGate>
  ));
  expect(
    await screen.findByLabelText("Documentos legais pendentes"),
  ).toBeInTheDocument();
  expect(screen.getByText("Workspace")).toBeInTheDocument();
  window.dispatchEvent(new Event("identityx:legal-overdue"));
  expect(
    await screen.findByText("Aceite necessário para continuar"),
  ).toBeInTheDocument();
  expect(screen.queryByText("Workspace")).toBeNull();
  window.dispatchEvent(new Event("identityx:legal-overdue"));
  expect(await screen.findByText("Workspace")).toBeInTheDocument();
  expect(status).toHaveBeenCalledTimes(3);
});

it("rechecks each future deadline once and cancels checks on unmount", () => {
  vi.useFakeTimers();
  const date = (ms: number) => new Date(Date.now() + ms).toISOString();
  const reload = vi.fn();
  const cancel = watchLegalDeadlines(
    date(1000),
    [-100, 1000, 2000, 3000].map((ms) => ({
      needs_acceptance: true,
      deadline: date(ms),
    })),
    reload,
  );
  vi.advanceTimersByTime(999);
  expect(reload).not.toHaveBeenCalled();
  vi.advanceTimersByTime(1);
  expect(reload).toHaveBeenCalledOnce();
  vi.advanceTimersByTime(1000);
  expect(reload).toHaveBeenCalledTimes(2);
  cancel();
  vi.advanceTimersByTime(1000);
  expect(reload).toHaveBeenCalledTimes(2);
});
