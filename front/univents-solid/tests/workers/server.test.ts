import { env } from "cloudflare:workers";
import { describe, expect, it } from "vitest";
import worker from "../../src/server";

const request = (url: string) => new Request(`http://localhost${url}`);

describe("worker routing", () => {
  it("does not route GET requests to the POST-only handlers", async () => {
    const response = await worker.fetch(request("/storage/upload"), env);

    // Non-POST traffic falls through to the static assets binding, so it must
    // never come back as the storage handler's JSON error shape.
    expect(response.status).not.toBe(400);
  });
});
