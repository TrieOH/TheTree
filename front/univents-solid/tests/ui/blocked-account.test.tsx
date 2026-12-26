import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@solidjs/testing-library";
import { afterEach, expect, it, vi } from "vitest";
import { AccountGate } from "@trieoh/front-core-solid";
import {
  clearBlock,
  httpBffTransport,
  observeIdentityResult,
} from "@trieoh/front-core/auth/bff/client";

const { logout } = vi.hoisted(() => ({ logout: vi.fn() }));

vi.mock("@trieoh/identityx-sdk-ts-solid", async (original) => ({
  ...(await original<object>()),
  useAuth: () => ({
    isAuthenticated: () => false,
    auth: { profile: () => undefined, logout },
  }),
}));

afterEach(() => {
  cleanup();
  clearBlock();
  logout.mockReset();
  vi.restoreAllMocks();
});

function open(problem: Parameters<typeof observeIdentityResult>[0]) {
  const signOut = vi.fn();
  observeIdentityResult(problem);
  render(() => (
    <AccountGate locale="pt" onSignOut={signOut}>
      <div>Workspace</div>
    </AccountGate>
  ));
  return signOut;
}

it("says why the account is banned and only leaves its data and the way out", async () => {
  const request = vi
    .spyOn(httpBffTransport, "call")
    .mockResolvedValue({ success: true, code: 204 });
  const signOut = open({
    error_id: "account-banned",
    reason: "Spam nos chats.",
    contact_email: "ajuda@example.test",
    data_access_token: "restricted",
  });
  expect(screen.getByRole("heading")).toHaveTextContent("Conta banida");
  expect(screen.getByText("Spam nos chats.")).toBeInTheDocument();
  expect(
    screen.getByRole("link", { name: "ajuda@example.test" }),
  ).toHaveAttribute("href", "mailto:ajuda@example.test");
  expect(screen.queryByText("Workspace")).toBeNull();
  expect(screen.queryByRole("switch")).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Encerrar conta" }));
  const dialog = await screen.findByRole("alertdialog");
  // Someone who can't sign in is not told to come back that way.
  expect(dialog).not.toHaveTextContent("Entre em até 30 dias");
  fireEvent.click(
    [...dialog.querySelectorAll("button")].find(
      (button) => button.textContent === "Encerrar conta",
    )!,
  );
  await waitFor(() => expect(signOut).toHaveBeenCalledOnce());
  expect(request).toHaveBeenCalledWith(
    "request",
    expect.objectContaining({ path: "/auth/deactivate" }),
  );
});

it("keeps the session of who only found the sign-ups closed", async () => {
  const signOut = open({ error_id: "sign-ups-closed" });
  expect(screen.getByRole("heading")).toHaveTextContent(
    "Cadastros encerrados",
  );
  expect(screen.queryByRole("button", { name: "Baixar meus dados" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Voltar ao login" }));
  await waitFor(() => expect(signOut).toHaveBeenCalledOnce());
  expect(logout).not.toHaveBeenCalled();
});
