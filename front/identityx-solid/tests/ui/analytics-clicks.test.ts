import {
  analyticsPrivacy,
  sanitizeAnalyticsEvent,
} from "@trieoh/front-core/analytics";
import { postHogConfig } from "@/shared/lib/posthog";
import { expect, it, vi } from "vitest";

it("records clicks once PostHog runs, without what the button says or links to", async () => {
  const events: any[] = [];
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({ autocapture_opt_out: false })));
  const link = document.createElement("a");
  link.href = "/profile/private-value";
  link.setAttribute("aria-label", "Profile of private-value");
  link.title = "private-value";
  link.className = "project-card";
  link.textContent = "private-value";
  link.addEventListener("click", (event) => event.preventDefault());
  document.body.appendChild(link);
  const { default: posthog } = await import("posthog-js");
  const key = "phc_local_click_test";
  const ours = postHogConfig.options!.before_send as (event: any) => any;
  // What the shared provider does.
  posthog.init(key, {
    ...analyticsPrivacy,
    api_host: "https://analytics.invalid",
    persistence: "memory",
    capture_pageview: true,
    capture_pageleave: false,
    before_send: (event) => {
      const clean = sanitizeAnalyticsEvent(ours(event), key);
      if (clean) events.push(clean);
      return null;
    },
  });
  const clicks = () => events.filter((event) => event.event === "$autocapture");
  try {
    link.click();
    expect(clicks()).toEqual([]);
    await vi.waitFor(
      () => {
        link.click();
        expect(clicks().length).toBeGreaterThan(0);
      },
      { timeout: 8000, interval: 200 },
    );
    expect(JSON.stringify(clicks())).toContain("project-card");
    expect(JSON.stringify(clicks())).not.toContain("private-value");
  } finally {
    posthog.opt_out_capturing();
    link.remove();
    vi.unstubAllGlobals();
  }
}, 10_000);
