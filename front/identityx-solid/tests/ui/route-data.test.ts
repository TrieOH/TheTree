import { QueryClient } from "@trieoh/front-core-solid";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { loadQueries, warmQuery } from "@/shared/lib/route-data";

const asked: string[] = [];
let decode: () => Promise<void>;

beforeEach(() => {
  asked.length = 0;
  decode = () => Promise.resolve();
  vi.stubGlobal(
    "Image",
    class {
      set src(value: string) {
        asked.push(value);
      }
      decode() {
        return decode();
      }
    },
  );
});
afterEach(() => vi.unstubAllGlobals());

const query = (key: string, data: unknown) => ({
  queryKey: [key],
  queryFn: () => Promise.resolve(data),
  staleTime: Infinity,
});

it("brings the pictures along with a list, a map or a single record", async () => {
  await loadQueries(new QueryClient(), [
    query("list", [{ pfp_url: "https://x/list.png" }, { pfp_url: null }]),
    query("map", { p1: { logo_url: "https://x/map.png" }, p2: null }),
    query("one", { id: "o", pfp_url: "https://x/one.png" }),
    query("none", null),
  ]);
  expect(asked.sort()).toEqual([
    "https://x/list.png",
    "https://x/map.png",
    "https://x/one.png",
  ]);
});

it("asks only for about a screenful of a long list", async () => {
  const people = Array.from({ length: 200 }, (_, i) => ({
    pfp_url: `https://x/many-${i}.png`,
  }));
  await loadQueries(new QueryClient(), [query("many", people)]);
  expect(asked).toHaveLength(24);
});

it("opens the page anyway when a picture is slow or broken", async () => {
  decode = () => new Promise(() => {});
  const slow = query("slow", [{ pfp_url: "https://x/slow.png" }]);
  await expect(warmQuery(new QueryClient(), slow, 20)).resolves.toBeUndefined();

  decode = () => Promise.reject(new Error("broken"));
  const broken = query("broken", [{ pfp_url: "https://x/broken.png" }]);
  await expect(
    loadQueries(new QueryClient(), [broken]),
  ).resolves.toBeUndefined();
});

it("stops reading a large list once the first 24 distinct images are queued", async () => {
  const records = Array.from({ length: 25 }, (_, i) => ({ logo_url: `https://x/early-${i}` }));
  const last = vi.fn(() => ({ logo_url: "https://x/unseen" }));
  Object.defineProperty(records, 24, { get: last });
  await loadQueries(new QueryClient(), [query("early", records)]);
  expect(asked).toHaveLength(24);
  expect(last).not.toHaveBeenCalled();
});
