import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@solidjs/testing-library";
import { afterEach, expect, it, vi } from "vitest";
import {
  AccountActions,
  LegalDocumentState,
  setAnalyticsOptOut,
} from "@trieoh/front-core-solid";
import { httpBffTransport } from "@trieoh/front-core/auth/bff/client";

afterEach(() => {
  cleanup();
  setAnalyticsOptOut(false);
  vi.restoreAllMocks();
});
it("only deactivates after explicit confirmation", async () => {
  const request = vi
    .spyOn(httpBffTransport, "call")
    .mockResolvedValue({ success: true, code: 204 });
  const signOut = vi.fn();
  render(() => <AccountActions locale="pt" onSignOut={signOut} />);
  fireEvent.click(screen.getByRole("button", { name: "Encerrar conta" }));
  expect(await screen.findByRole("alertdialog")).toBeInTheDocument();
  expect(request).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Cancelar" }));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  expect(request).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Encerrar conta" }));
  const dialog = await screen.findByRole("alertdialog");
  const action = Array.from(dialog.querySelectorAll("button")).find(
    (b) => b.textContent === "Encerrar conta",
  );
  fireEvent.click(action!);
  await waitFor(() => expect(signOut).toHaveBeenCalledOnce());
  expect(request).toHaveBeenCalledWith("request", {
    target: "identityx",
    method: "POST",
    path: "/auth/deactivate",
    body: {},
  });
});
it("saves the usage analytics switch and hides it for restricted tokens", async () => {
  render(() => <AccountActions locale="pt" />);
  fireEvent.click(screen.getByRole("switch", { name: "Análise de uso" }));
  expect(
    await screen.findByText("Desativada neste navegador."),
  ).toBeInTheDocument();
  cleanup();
  render(() => <AccountActions locale="pt" token="restricted" />);
  expect(screen.queryByRole("switch")).toBeNull();
});
it("offers retry on failed document loads", () => {
  const retry = vi.fn();
  render(() => (
    <LegalDocumentState locale="pt" loading={false} failed retry={retry} />
  ));
  fireEvent.click(screen.getByRole("button", { name: "Tentar novamente" }));
  expect(retry).toHaveBeenCalledOnce();
});
