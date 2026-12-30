import {
  cleanCrashPath,
  cleanCrashText,
  isExpected,
  reportCrash,
  resetCrashReports,
  startCrashReports,
} from "@/shared/lib/crashes";
import { ANALYTICS_OPT_OUT_KEY } from "@trieoh/front-core/analytics";
import { gunzipSync } from "node:zlib";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const endpoint = "https://crashes.invalid";
const send = vi.fn();

/** What left the browser, whichever way the SDK sent it. */
function reports(): Record<string, any>[] {
  return send.mock.calls.flatMap(([url, init]) => {
    if (!String(url).startsWith(endpoint)) return [];
    const bytes = typeof init?.body === "string" ? init.body : Buffer.from(init.body);
    const zipped = bytes[0] === 0x1f && bytes[1] === 0x8b;
    const body = JSON.parse((zipped ? gunzipSync(bytes) : bytes).toString());
    return Array.isArray(body) ? body : (body.batch ?? [body]);
  });
}

const start = () =>
  startCrashReports({ app: "identityx", version: "v9.9.9", key: "phc_test_crashes", host: endpoint });

beforeEach(() => {
  resetCrashReports();
  send.mockReset().mockImplementation(async () => Response.json({ status: 1 }));
  vi.stubGlobal("fetch", send);
});

afterEach(() => {
  resetCrashReports();
  localStorage.removeItem(ANALYTICS_OPT_OUT_KEY);
  history.replaceState(null, "", "/");
  vi.unstubAllGlobals();
});

describe("crash reports", () => {
  it("sends the error, page and version, and nothing about the visitor", async () => {
    history.replaceState(null, "", "/profile/maria?token=private-value#code=private-value");
    const cookies = document.cookie;
    start();
    reportCrash(new TypeError("cannot read seat of maria@example.com, CPF 123.456.789-09"));

    await vi.waitFor(() => expect(reports()).toHaveLength(1), { timeout: 8000 });
    const [report] = reports();
    expect(report.event).toBe("$exception");
    expect(report.properties).toMatchObject({
      app: "identityx",
      version: "v9.9.9",
      $pathname: "/profile/{name}",
      $process_person_profile: false,
    });
    expect(report.properties.$exception_list[0]).toMatchObject({
      type: "TypeError",
      value: "cannot read seat of {email}, CPF {number}",
    });
    expect(report.properties.$exception_list[0].stacktrace.frames.length).toBeGreaterThan(0);

    const raw = JSON.stringify(report);
    expect(raw).not.toMatch(/maria|private-value|123\.456/);
    expect(raw).not.toMatch(/\$(?:current_url|referrer|session_id|device_id|raw_user_agent|timezone|set)"/);
    expect(document.cookie).toBe(cookies);
    expect(Object.keys(localStorage).filter((key) => key.startsWith("ph_"))).toEqual([]);
  }, 10_000);

  it("hears what nobody caught, once", async () => {
    start();
    const error = new Error("nobody caught this");
    window.dispatchEvent(new ErrorEvent("error", { error, message: error.message }));
    reportCrash(error);
    await vi.waitFor(() => expect(reports()).toHaveLength(1), { timeout: 8000 });
    expect(reports()[0].properties.$exception_list[0].value).toBe("nobody caught this");
  }, 10_000);

  it("stops after ten, so a page in a loop can't flood it", async () => {
    start();
    for (let i = 0; i < 50; i++) reportCrash(new Error(`loop ${"x".repeat(i)}`));
    await vi.waitFor(() => expect(reports().length).toBeGreaterThanOrEqual(10), { timeout: 8000 });
    await new Promise((resolve) => setTimeout(resolve, 200));
    expect(reports()).toHaveLength(10);
  }, 10_000);

  it("sends nothing when usage analytics is off, or without a key", async () => {
    localStorage.setItem(ANALYTICS_OPT_OUT_KEY, "1");
    start();
    reportCrash(new Error("opted out"));
    resetCrashReports();
    localStorage.removeItem(ANALYTICS_OPT_OUT_KEY);
    startCrashReports({ app: "identityx", key: "phc_" });
    reportCrash(new Error("no key"));
    await new Promise((resolve) => setTimeout(resolve, 200));
    expect(send).not.toHaveBeenCalled();
  });

  it("leaves out what isn't a crash", () => {
    expect(isExpected({ envelope: { code: 404 }, message: "not found" })).toBe(true);
    expect(isExpected(new TypeError("Failed to fetch"))).toBe(true);
    expect(isExpected(new DOMException("stopped", "AbortError"))).toBe(true);
    expect(isExpected("Script error.")).toBe(true);
    expect(isExpected(undefined)).toBe(true);
    // A visitor on an old page after a release: the page really breaks.
    expect(isExpected(new TypeError("Failed to fetch dynamically imported module: /a.js"))).toBe(false);
    expect(isExpected(new TypeError("x is not a function"))).toBe(false);
  });

  it("hides IDs, credentials and names", () => {
    expect(cleanCrashPath("/admin/projects/01a006b7-c423-781d-9769-4a5c5acfd350/emails?x=1")).toBe(
      "/admin/projects/{id}/emails",
    );
    expect(cleanCrashPath("/profile/edit")).toBe("/profile/edit");
    expect(cleanCrashText("Bearer abc.def and token=abc&x=1")).toBe("{token} and token={hidden}&x=1");
  });
});
