import { render, screen } from "@solidjs/testing-library";
import { AuthProvider } from "@trieoh/identityx-sdk-ts-solid";
import { AuthenticatedPostHogProvider } from "@trieoh/front-core-solid";
import { expect, it } from "vitest";

it("shares the app's IdentityX context with front-core-solid", () => {
  render(() => (
    <AuthProvider isProjectMode={false} waitSession={false}>
      <AuthenticatedPostHogProvider config={{ key: "" }}>
        <main>App content</main>
      </AuthenticatedPostHogProvider>
    </AuthProvider>
  ));

  expect(screen.getByRole("main")).toHaveTextContent("App content");
});
