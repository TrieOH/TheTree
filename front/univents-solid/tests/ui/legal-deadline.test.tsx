import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@solidjs/testing-library";
import { flush } from "solid-js";
import { afterEach, expect, it, vi } from "vitest";
import { AccountGate } from "@trieoh/front-core-solid";
import { watchLegalDeadlines } from "@trieoh/front-core/auth/bff/client";

const { status, accept, refresh, profile } = vi.hoisted(() => ({
  status: vi.fn(),
  accept: vi.fn(),
  refresh: vi.fn(),
  profile: { id: "person", legal_acceptance_due: "2020-01-01T00:00:00Z" },
}));

vi.mock("@trieoh/identityx-api", async (original) => ({
  ...(await original<object>()),
  getMyLegalDocuments: status,
  acceptPlatformLegalDocument: accept,
}));
vi.mock("@trieoh/identityx-sdk-ts-solid", async (original) => ({
  ...(await original<object>()),
  useAuth: () => ({
    isAuthenticated: () => true,
    auth: { profile: () => profile, refresh },
  }),
}));

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  status.mockReset();
  accept.mockReset();
  refresh.mockReset();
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

it("records an acceptance only for documents the person ticked", async () => {
  const pending = (kind: string, needed: boolean) => ({
    kind,
    needs_acceptance: needed,
    current_version: "3.0",
    deadline: "2099-01-31T12:00:00Z",
  });
  const reply = (needed: boolean) => ({
    status: 200,
    data: {
      blocked: false,
      items: [pending("terms", needed), pending("privacy_policy", needed)],
    },
  });
  status.mockResolvedValueOnce(reply(true)).mockResolvedValue(reply(false));
  accept.mockResolvedValue({ status: 204 });
  refresh.mockResolvedValue({ success: true });
  render(() => (
    <AccountGate locale="pt" legalUrls={{ terms: "/terms" }}>
      <div>Workspace</div>
    </AccountGate>
  ));
  const notice = await screen.findByLabelText("Documentos legais pendentes");
  expect(notice).toHaveTextContent(
    "Termos de uso e Política de Privacidade. Aceite até 31 de jan. de 2099.",
  );
  fireEvent.click(screen.getByRole("button", { name: "Revisar" }));
  const dialog = await screen.findByRole("dialog");
  const [terms, privacy] = [...dialog.querySelectorAll("input")];
  const submit = () =>
    fireEvent.click(screen.getByRole("button", { name: "Aceitar" }));

  fireEvent.click(terms!);
  flush();
  submit();
  expect(
    await screen.findByText(
      "Aceite este documento para continuar: Política de Privacidade.",
    ),
  ).toBeInTheDocument();
  expect(accept).not.toHaveBeenCalled();

  fireEvent.click(privacy!);
  flush();
  submit();
  await waitFor(() => expect(notice).not.toBeInTheDocument());
  const body = { version: "3.0", language: "pt" };
  expect(accept.mock.calls).toEqual([
    ["terms", body],
    ["privacy_policy", body],
  ]);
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
