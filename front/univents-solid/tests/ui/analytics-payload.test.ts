import {
  analyticsPrivacy,
  sanitizeAnalyticsEvent,
} from "@trieoh/front-core/analytics";
import { expect, it, vi } from "vitest";

it("filters the actual PostHog capture payload without contacting the collector", async () => {
  const endpoint = "https://analytics.invalid";
  const send = vi.fn(async () => Response.json({ status: 1 }));
  vi.stubGlobal("fetch", send);
  const previous = location.href;
  try {
    history.replaceState(
      null,
      "",
      "/auth/verify?token=private-value#access_token=private-value",
    );
    const { default: posthog } = await import("posthog-js");
    const key = "phc_local_privacy_test";
    const client = posthog.init(
      key,
      {
        ...analyticsPrivacy,
        api_host: endpoint,
        api_transport: "fetch",
        persistence: "memory",
        disable_external_dependency_loading: true,
        advanced_disable_flags: true,
        disable_compression: true,
        request_batching: false,
        capture_pageview: false,
        capture_pageleave: false,
        before_send: (event) => sanitizeAnalyticsEvent(event, key),
      },
      "privacyTest",
    );
    client.identify("account-42");
    client.capture(
      "privacy-test",
      {
        $set: {
          email: "private-value@example.test",
          $referrer: "/callback?code=private-value",
        },
        $set_once: {
          $initial_current_url:
            "https://app.test/auth?next=%2F%3Ftoken%3Dprivate-value",
        },
        $current_url: location.href,
        nested: [{ href: "/auth/reset?token=private-value" }],
      },
      { send_instantly: true },
    );
    await vi.waitFor(() => expect(send).toHaveBeenCalled());
    const payloads = send.mock.calls.map((call) =>
      String((call as unknown as [string, RequestInit])[1].body),
    );
    expect(payloads.join(" ")).toContain("privacy-test");
    expect(payloads.join(" ")).toContain("account-42");
    expect(payloads.join(" ")).not.toContain("private-value");
    client.opt_out_capturing();
  } finally {
    history.replaceState(null, "", previous);
    vi.unstubAllGlobals();
  }
});
