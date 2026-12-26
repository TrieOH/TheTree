import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@solidjs/testing-library";
import { TanStackQueryProvider } from "@trieoh/front-core-solid";
import type { ParentProps } from "solid-js";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { IntrospectPage } from "@/features/introspect/ui/IntrospectPage";
import { appQueryClient } from "@/shared/lib/query-client";

const { introspect, getJWKS } = vi.hoisted(() => ({
  introspect: vi.fn(),
  getJWKS: vi.fn(),
}));

vi.mock("@trieoh/identityx-api", () => ({ getJWKS }));
vi.mock("@trieoh/identityx-sdk-ts-solid", () => ({
  useAuth: () => ({ auth: { introspect }, isAuthenticated: () => false }),
}));
vi.mock("@/features/admin/shell/PublicPage", () => ({
  PublicPage: (props: ParentProps) => <main>{props.children}</main>,
}));

beforeEach(() => {
  introspect.mockReset();
  getJWKS.mockReset();
  appQueryClient.clear();
});
afterEach(cleanup);

function paste(value: string) {
  render(() => (
    <TanStackQueryProvider client={appQueryClient}>
      <IntrospectPage />
    </TanStackQueryProvider>
  ));
  fireEvent.input(screen.getByLabelText("Token or API key"), {
    target: { value },
  });
}

it("sends an API key only when asked to check it", async () => {
  const key = `acme_v1_live_${"x".repeat(128)}`;
  introspect.mockResolvedValue({ success: false, code: 401, message: "" });
  paste(key);

  const check = await screen.findByRole("button", { name: "Check key" });
  expect(introspect).not.toHaveBeenCalled();

  fireEvent.click(check);
  await screen.findByText("Invalid API key");
  expect(introspect).toHaveBeenCalledExactlyOnceWith(key);
});

it("asks only for the public keys to check a token", async () => {
  const part = (value: object) =>
    btoa(JSON.stringify(value)).replace(/=+$/, "");
  const project = "0197a0e2-2222-7000-8000-00000000000a";
  getJWKS.mockResolvedValue({ status: 200, data: { keys: [] } });
  paste(
    `${part({ alg: "EdDSA", kid: "k" })}.${part({ subject: { project_id: project } })}.c2ln`,
  );

  await screen.findByText("Unknown signing key");
  await waitFor(() =>
    expect(getJWKS.mock.calls).toEqual([
      [{ project_id: project }],
      [{ project_id: project }],
    ]),
  );
  expect(introspect).not.toHaveBeenCalled();
});
