import { cleanup, fireEvent, render, screen } from "@solidjs/testing-library";
import { afterEach, expect, it, vi } from "vitest";
import { AccountSecurity } from "@/features/profile/ui/config/AccountSecurity";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("creates keys through the Worker and hides the raw value after saving", async () => {
  const request = vi.fn(async (_url: string, options: RequestInit) => {
    const body = JSON.parse(String(options.body));
    return Response.json(
      body.action === "create"
        ? { raw_key: "one-time-value" }
        : { items: [] },
    );
  });
  vi.stubGlobal("fetch", request);
  render(() => <AccountSecurity />);
  await fireEvent.click(screen.getByText("Ver minhas chaves"));
  const field = await screen.findByRole("textbox", { name: "Nome da nova chave" });
  await fireEvent.input(field, { target: { value: "Importação" } });
  await fireEvent.click(screen.getByText("Criar chave"));
  expect(await screen.findByText("one-time-value")).toBeInTheDocument();
  expect(request.mock.calls[1]?.[0]).toBe("/api/account/security");
  expect(JSON.parse(String(request.mock.calls[1]?.[1].body))).toEqual({
    action: "create",
    name: "Importação",
  });
  await fireEvent.click(screen.getByText("Já salvei"));
  expect(screen.queryByText("one-time-value")).toBeNull();
  expect(screen.queryByText("Consultar usuário")).toBeNull();
});

it("keeps revocation optional when changing the password", async () => {
  render(() => <AccountSecurity />);
  const checkbox = screen.getByRole("checkbox", {
    name: "Revogar também minhas chaves de API",
  });
  expect(checkbox).not.toBeChecked();
  await fireEvent.click(checkbox);
  expect(checkbox).toBeChecked();
  await fireEvent.click(checkbox);
  expect(checkbox).not.toBeChecked();
});
