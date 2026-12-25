import { cleanup, render } from "@solidjs/testing-library";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

type Subject = { id: string; email: string | null };

const h = vi.hoisted(() => ({
  identify: vi.fn(),
  reset: vi.fn(),
  init: vi.fn(),
  loaded: { value: false },
  setSubject: (_subject: { id: string; email: string | null } | null) => { },
}));

vi.mock("posthog-js", () => ({
  default: {
    get __loaded() {
      return h.loaded.value;
    },
    init: h.init,
    identify: h.identify,
    reset: h.reset,
    get_property: () => "actor-1",
  },
}));

vi.mock("@trieoh/identityx-sdk-ts-solid", async () => {
  const { createSignal } = await import("solid-js");
  const [subject, setSubject] = createSignal<Subject | null>({
    id: "actor-1",
    email: "maria@example.com",
  });
  h.setSubject = setSubject;

  return {
    useAuth: () => ({
      auth: { profile: subject },
      isAuthenticated: () => subject() !== null,
      isInitializing: () => false,
    }),
  };
});

const { AuthenticatedPostHogProvider } = await import("@trieoh/front-core-solid");

const provider = (key: string, capturePageview?: boolean | "history_change") =>
  render(() => (
    <AuthenticatedPostHogProvider config={{ key, capturePageview }}>
      <div>child</div>
    </AuthenticatedPostHogProvider>
  ));

describe("AuthenticatedPostHogProvider", () => {
  afterEach(cleanup);

  beforeEach(() => {
    h.identify.mockClear();
    h.reset.mockClear();
    h.init.mockClear();
    h.loaded.value = false;
    h.setSubject({ id: "actor-1", email: "maria@example.com" });
  });

  it("initializes the client and renders its children", async () => {
    const view = provider("phc_test");

    expect(view.getByText("child")).toBeTruthy();
    // posthog-js is a lazy chunk: init lands once the browser is idle.
    await vi.waitFor(() => expect(h.init).toHaveBeenCalled());
    expect(h.init).toHaveBeenCalledWith(
      "phc_test",
      expect.objectContaining({
        api_host: "https://us.i.posthog.com",
        // Pageviews must stay on: Web/Product Analytics read them.
        capture_pageview: "history_change",
      }),
    );
  });

  it("lets the app turn pageviews off explicitly", async () => {
    provider("phc_test", false);

    await vi.waitFor(() => expect(h.init).toHaveBeenCalled());
    expect(h.init).toHaveBeenCalledWith(
      "phc_test",
      expect.objectContaining({ capture_pageview: false }),
    );
  });

  it("keeps the placeholder key from initializing", async () => {
    provider("phc_xxx");

    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(h.init).not.toHaveBeenCalled();
  });

  it("identifies the session subject by id only, without its email", async () => {
    h.loaded.value = true;
    provider("phc_test");

    await vi.waitFor(() =>
      expect(h.identify).toHaveBeenCalledWith("actor-1"),
    );
  });

  it("resets the person once the session is gone", async () => {
    h.loaded.value = true;
    provider("phc_test");
    await vi.waitFor(() => expect(h.identify).toHaveBeenCalled());

    h.setSubject(null);

    await vi.waitFor(() => expect(h.reset).toHaveBeenCalled());
  });
});

it("removes auth query and fragment credentials from analytics URLs", async () => {
  const {cleanAnalyticsUrl}=await import("@trieoh/front-core/analytics");
  expect(cleanAnalyticsUrl("/auth/verify?token=secret&keep=ok#access_token=also-secret")).toBe("/auth/verify?keep=ok");
  expect(cleanAnalyticsUrl("https://app.test/auth?data_access_token=limited&state=a&code=b")).toBe("https://app.test/auth");
});
