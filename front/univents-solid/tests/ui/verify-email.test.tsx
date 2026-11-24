import type { JSX } from "@solidjs/web";
import { fireEvent, render, screen, waitFor, within } from "@solidjs/testing-library";
import { describe, expect, it, vi } from "vitest";
import { ResendVerificationForm } from "@/features/auths/ui/ResendVerificationForm";
import { VerifyEmailStatus } from "@/features/auths/ui/VerifyEmailStatus";

const { resend, toast } = vi.hoisted(() => ({
  resend: vi.fn(),
  toast: { error: vi.fn(), success: vi.fn() },
}));

vi.mock("@/shared/ui/toast", () => ({ toast }));

vi.mock("@trieoh/identityx-sdk-ts-solid", () => ({
  useAuth: () => ({ auth: { profile: () => null, resendVerifyEmail: resend } }),
}));

vi.mock("@tanstack/solid-router", () => ({
  Link: (props: { to: string; children: JSX.Element }) => (
    <a href={props.to}>{props.children}</a>
  ),
}));

describe("VerifyEmailStatus", () => {
  it("waits for one verification and only retries when requested", async () => {
    let finish!: (result: { success: boolean; message: string; code?: number }) => void;
    const verify = vi.fn(() => new Promise<{ success: boolean; message: string; code?: number }>(
      (resolve) => { finish = resolve; },
    ));
    const onVerified = vi.fn(async () => {});

    render(() => (
      <VerifyEmailStatus token="test-token" verify={verify} onVerified={onVerified} redirectTo="/profile" />
    ));

    await waitFor(() => expect(verify).toHaveBeenCalledExactlyOnceWith("test-token"));
    expect(screen.getByRole("status")).toHaveTextContent("Verificando seu e-mail");
    expect(screen.queryByRole("button")).not.toBeInTheDocument();

    finish({ success: false, message: "Link inválido", code: 503 });
    expect(await screen.findByRole("alert")).toHaveTextContent("temporariamente indisponível");
    expect(toast.error).not.toHaveBeenCalled();
    const retry = await screen.findByRole("button", { name: "Tentar novamente" });
    expect(verify).toHaveBeenCalledTimes(1);
    fireEvent.click(retry);
    fireEvent.click(retry);
    expect(verify).toHaveBeenCalledTimes(2);

    finish({ success: true, message: "Confirmado" });
    expect(await screen.findByRole("link", { name: "Entrar na minha conta" })).toBeInTheDocument();
    expect(onVerified).toHaveBeenCalledExactlyOnceWith(true);
    expect(toast.success).toHaveBeenCalledExactlyOnceWith("E-mail verificado com sucesso.");
    expect(verify).toHaveBeenCalledTimes(2);
  });
});

describe("ResendVerificationForm", () => {
  it("accepts an email without a session and prevents duplicate sends while waiting", async () => {
    let finish!: (result: { success: boolean }) => void;
    resend.mockImplementationOnce(() => new Promise<{ success: boolean }>(
      (resolve) => { finish = resolve; },
    ));

    const { container } = render(() => <ResendVerificationForm />);

    fireEvent.input(screen.getByRole("textbox", { name: "E-mail da conta" }), {
      target: { value: "participante@example.test" },
    });
    const form = screen.getByRole("button", { name: "Solicitar novo link" }).closest("form")!;
    fireEvent.submit(form);
    fireEvent.submit(form);
    expect(resend).toHaveBeenCalledExactlyOnceWith("participante@example.test");

    finish({ success: true });
    const view = within(container);
    expect(await view.findByRole("status")).toHaveTextContent("Confira sua caixa de entrada");
    expect(toast.success).toHaveBeenCalledWith("Solicitação recebida.");
    expect(view.queryByRole("textbox")).not.toBeInTheDocument();
    fireEvent.click(view.getByRole("button", { name: "Solicitar para outro e-mail" }));
    expect(await view.findByRole("textbox", { name: "E-mail da conta" })).toBeInTheDocument();
  });
});
