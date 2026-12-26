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
it("asks for the personal project names when IdentityX wants them", async () => {
  const refused = {
    success: false,
    code: 400,
    message: "confirm_project_names must match",
    error_id: "project-names-confirmation-mismatch",
  };
  const request = vi
    .spyOn(httpBffTransport, "call")
    .mockResolvedValueOnce(refused)
    .mockResolvedValueOnce(refused)
    .mockResolvedValueOnce({ success: true, code: 204 });
  const signOut = vi.fn();
  render(() => <AccountActions locale="en" onSignOut={signOut} />);
  fireEvent.click(screen.getByRole("button", { name: "Close account" }));
  const dialog = await screen.findByRole("alertdialog");
  const confirm = () =>
    fireEvent.click(
      Array.from(dialog.querySelectorAll("button")).find(
        (b) => b.textContent === "Close account",
      )!,
    );
  confirm();
  const names = await screen.findByLabelText("Project names");
  expect(screen.queryByText(/don't match/)).toBeNull();
  confirm();
  expect(
    await screen.findByText("Type the name of each project."),
  ).toBeInTheDocument();
  expect(request).toHaveBeenCalledTimes(1);
  fireEvent.input(names, { target: { value: "Wrong" } });
  await waitFor(() => expect(names).toHaveValue("Wrong"));
  confirm();
  expect(await screen.findByText(/don't match/)).toBeInTheDocument();
  expect(signOut).not.toHaveBeenCalled();
  fireEvent.input(names, { target: { value: " Acme Events \n\nStudio Norte" } });
  await waitFor(() => expect(names).toHaveValue(" Acme Events \n\nStudio Norte"));
  confirm();
  await waitFor(() => expect(signOut).toHaveBeenCalledOnce());
  expect(request).toHaveBeenLastCalledWith("request", {
    target: "identityx",
    method: "POST",
    path: "/auth/deactivate",
    body: { confirm_project_names: ["Acme Events", "Studio Norte"] },
  });
});
it("saves the usage analytics switch", async () => {
  render(() => <AccountActions locale="pt" />);
  fireEvent.click(screen.getByRole("switch", { name: "Análise de uso" }));
  expect(
    await screen.findByText("Desativada neste navegador."),
  ).toBeInTheDocument();
});
it("offers retry on failed document loads", () => {
  const retry = vi.fn();
  render(() => (
    <LegalDocumentState locale="pt" loading={false} failed retry={retry} />
  ));
  fireEvent.click(screen.getByRole("button", { name: "Tentar novamente" }));
  expect(retry).toHaveBeenCalledOnce();
});
