import { cleanup, render, screen, fireEvent, waitFor } from "@solidjs/testing-library";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  AuthProvider,
  ModernAuth,
  type AuthService,
} from "@trieoh/identityx-sdk-ts-solid";

afterEach(cleanup);

describe("ModernAuth flow navigation", () => {
  it("transitions between signin, signup and forgot-password when clicking toggle buttons", async () => {
    render(() => (
      <AuthProvider isProjectMode={false} waitSession={false}>
        <ModernAuth initialView="signin" />
      </AuthProvider>
    ));

    // Initially in signin
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Bem-vindo de volta");
    expect(screen.getByRole("button", { name: "Cadastre-se" })).toBeInTheDocument();

    // Click "Cadastre-se"
    const signUpToggle = screen.getByRole("button", { name: "Cadastre-se" });
    fireEvent.click(signUpToggle);
    await Promise.resolve();

    // Expect to transition to signup
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Criar sua conta");
    expect(screen.getByRole("button", { name: "Faça login" })).toBeInTheDocument();

    // Click "Faça login" to return to signin
    const signInToggle = screen.getByRole("button", { name: "Faça login" });
    fireEvent.click(signInToggle);
    await Promise.resolve();

    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Bem-vindo de volta");

    // Click "Esqueceu a senha?"
    const forgotPasswordLink = screen.getByRole("button", { name: "Esqueceu a senha?" });
    fireEvent.click(forgotPasswordLink);
    await Promise.resolve();

    // Expect to transition to forgot-password
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Recuperar senha");
    expect(screen.getByRole("button", { name: "Voltar ao login" })).toBeInTheDocument();

    // Click "Voltar ao login"
    const backToLoginToggle = screen.getByRole("button", { name: "Voltar ao login" });
    fireEvent.click(backToLoginToggle);
    await Promise.resolve();

    // Expect to be back at signin
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Bem-vindo de volta");
  });
});

describe("ModernAuth sign-up documents", () => {
  const terms = {
    document: "terms" as const,
    version: "2.1",
    label: "Termos de uso",
    url: "/terms",
    language: "pt",
  };

  const openSignUp = (register: AuthService["register"], onChanged = vi.fn()) => {
    render(() => (
      <AuthProvider
        isProjectMode={false}
        waitSession={false}
        adapter={{
          createAuth: ({ defaultAuth }) => ({ ...defaultAuth, register }),
          restoreSession: async () => false,
        }}
      >
        <ModernAuth
          initialView="signup"
          legalDocuments={[terms]}
          onLegalDocumentsChanged={onChanged}
        />
      </AuthProvider>
    ));
    const type = (label: string, value: string) =>
      fireEvent.input(screen.getByLabelText(label), { target: { value } });
    type("E-mail", "ana@example.test");
    type("Senha", "S3curePassw0rd!");
    type("Confirmar senha", "S3curePassw0rd!");
    return onChanged;
  };
  const accept = async () => {
    fireEvent.click(screen.getByRole("checkbox"));
    await waitFor(() => expect(screen.getByRole("checkbox")).toBeChecked());
    await Promise.resolve();
  };
  const submit = () => fireEvent.click(screen.getByRole("button", { name: "Criar conta" }));
  const answer = { module: "test", message: "", timestamp: "", code: 201 };

  it("only signs up once the documents are accepted, and sends the versions shown", async () => {
    const register = vi.fn<AuthService["register"]>(async () => ({
      ...answer,
      success: true,
      data: undefined,
    }));
    openSignUp(register);

    submit();
    expect(await screen.findByText(/Aceite este documento/)).toBeInTheDocument();
    expect(register).not.toHaveBeenCalled();

    await accept();
    submit();
    await waitFor(() => expect(register).toHaveBeenCalledTimes(1));
    expect(register).toHaveBeenCalledWith("ana@example.test", "S3curePassw0rd!", [
      { document: "terms", version: "2.1", accepted: true, language: "pt" },
    ]);
  });

  it.each(["legal-version-outdated", "legal-acceptance-required"])(
    "loads the documents again and asks for a new tick on %s",
    async (error_id) => {
      const changed = openSignUp(async () => ({
        ...answer,
        code: 409,
        success: false,
        error_id,
      }));

      await accept();
      submit();

      expect(await screen.findByText(/foram atualizados/)).toBeInTheDocument();
      expect(changed).toHaveBeenCalledTimes(1);
      expect(screen.getByRole("checkbox")).not.toBeChecked();
    },
  );
});
