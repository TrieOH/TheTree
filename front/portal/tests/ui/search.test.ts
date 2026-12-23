import { describe, expect, it } from "vitest";
import type { ApiModel, ApiOperation } from "@/features/api-reference/model";
import type { Issue } from "@/features/issues/model";
import { buildIndex, wordsOf, type Entry } from "@/features/search/entries";
import { keepInReach } from "@/shared/charts/pan";
import { ROW, draw, widthOf } from "@/features/search/layout";
import { levelsOf, pageOf, pathKey, search, type TrieNode } from "@/features/search/trie";

const op = (id: string, method: ApiOperation["method"], path: string, summary: string, more: Partial<ApiOperation> = {}) =>
  ({ id, method, path, summary, description: "", requestBody: null, responses: [], problems: [], ...more }) as ApiOperation;
const ref = (name: string) => ({ ref: name });

const api = {
  tags: [
    {
      name: "wallets",
      description: "",
      operations: [
        op("createWallet", "post", "/wallets", "Create a wallet", {
          requestBody: { schema: ref("CreateWallet") } as ApiOperation["requestBody"],
          responses: [{ status: "201", schema: ref("Wallet") }] as ApiOperation["responses"],
          problems: ["wallet-exists-already", "invalid-access-token"],
        }),
        op("listWallets", "get", "/wallets", "List wallets", {
          responses: [{ status: "200", schema: { type: "array", items: ref("Wallet") } }] as ApiOperation["responses"],
        }),
        ...Array.from({ length: 12 }, (_, i) => op(`zebra${i}`, "get", `/zebra/${i}`, `Zebra ${String.fromCharCode(97 + i)}`)),
      ],
    },
  ],
  schemas: {
    Wallet: { type: "object", properties: { owner: ref("WalletOwner") } },
    WalletOwner: { type: "object" },
    CreateWallet: { type: "object" },
  },
} as unknown as ApiModel;

const issue = { id: "i", identifier: "TRI-14", title: "Wallets load slowly", service: "payssage", project: "Payssage", priority: 2, labels: [], stateType: "backlog" } as unknown as Issue;
const index = buildIndex({ apis: [{ service: "payssage", api }, { service: "wspr", api: null }], issues: [issue] });

const labels = (nodes: readonly TrieNode[]) => nodes.map((node) => node.label);
const deep = (node: TrieNode): Entry[] => (node.entry ? [node.entry] : node.kids().flatMap(deep));

describe("wordsOf", () => {
  it("splits names the way people read them", () => {
    expect(wordsOf("ListAPIKeys")).toEqual(["list", "api", "keys"]);
    expect(wordsOf("/api-keys/{key_id}")).toEqual(["api", "keys", "key", "id"]);
    expect(wordsOf("Política de reembolso")).toEqual(["política", "de", "reembolso"]);
  });
});

describe("search", () => {
  it("opens what was typed into the words it can become", () => {
    const root = search(index, "wall")!;
    expect(root.label).toBe("wall");
    expect(new Set(labels(root.kids()))).toEqual(new Set(["wallet", "wallets"]));
    expect(root.kids().every((word) => word.typed === 4)).toBe(true);
    expect(root.first).toBe(root.kids()[0].first);
  });

  it("needs every earlier word to match, in any order and from any field", () => {
    // Under both "wallet" and "wallets", but the one thing.
    const found = new Set(deep(search(index, "payssage post wal")!).map((entry) => entry.id));
    expect([...found]).toEqual(["endpoint:payssage:createWallet"]);
    expect(new Set(deep(search(index, "schema wallet")!).map((entry) => entry.label))).toEqual(new Set(["Wallet", "WalletOwner", "CreateWallet"]));
    expect(deep(search(index, "wallet schema")!).map((entry) => entry.kind)).toEqual(["schema", "schema", "schema"]);
  });

  it("finds an issue by its number and an error by its status", () => {
    expect(deep(search(index, "tri 14")!).map((entry) => entry.label)).toEqual(["Wallets load slowly"]);
    expect(deep(search(index, "429")!).every((entry) => entry.kind === "error" && entry.problem.status === 429)).toBe(true);
  });

  it("says nothing for nothing", () => {
    expect(search(index, "  ")).toBeNull();
    expect(search(index, "xyzzy")).toBeNull();
  });
});

describe("what things lead to", () => {
  const lead = (id: string) => index.related(index.find(id)!).map((entry) => entry.id);

  it("links endpoints with their schemas and errors, both ways", () => {
    expect(lead("endpoint:payssage:createWallet")).toEqual(
      expect.arrayContaining(["schema:payssage:CreateWallet", "schema:payssage:Wallet"]),
    );
    expect(lead("schema:payssage:Wallet")).toEqual([
      "endpoint:payssage:createWallet",
      "endpoint:payssage:listWallets",
      "schema:payssage:WalletOwner",
    ]);
    const shared = index.error("payssage", "invalid-access-token");
    if (shared) expect(lead(shared.id)).toContain("endpoint:payssage:createWallet");
  });

  it("never leads a thing to itself", () => {
    for (const entry of index.entries) expect(index.related(entry)).not.toContain(entry);
  });

  it("gives every entry its own id", () => {
    expect(new Set(index.entries.map((entry) => entry.id)).size).toBe(index.entries.length);
  });
});

describe("levels", () => {
  const root = search(index, "zebra")!;

  it("pages a long level and comes back around", () => {
    const first = pageOf(root);
    expect(labels(first).at(-1)).toBe("5 more");
    const second = pageOf(root, first.at(-1)!.page);
    expect(second).toHaveLength(6);
    expect(second.at(-1)).toMatchObject({ label: "Back to the first", page: 0 });
    expect(new Set([...labels(first), ...labels(second)]).size).toBe(14);
  });

  it("opens one level per step, each on its own page", () => {
    const step = root.kids()[2];
    expect(levelsOf(root, [step.id], {}).map((level) => level.node.label)).toEqual(["zebra", step.label]);
    expect(levelsOf(root, ["gone"], {})).toHaveLength(1);
    expect(labels(levelsOf(root, [], { [pathKey([])]: 7 })[0].kids)).toContain("Back to the first");
  });
});

describe("draw", () => {
  it("spaces a level evenly and centers it on the word that opened it", () => {
    const root = search(index, "zebra")!;
    const levels = levelsOf(root, [], {});
    const drawing = draw(levels, [], (text) => text.length * 8);
    const ys = drawing.nodes.map((node) => node.y);
    expect(ys[0] + ys.at(-1)!).toBe(0);
    for (let i = 1; i < ys.length; i++) expect(ys[i] - ys[i - 1]).toBe(ROW);
    expect(new Set(drawing.nodes.map((node) => node.x)).size).toBe(1);
    expect(new Set(drawing.nodes.map((node) => node.key)).size).toBe(drawing.nodes.length);
    expect(drawing.focus.right).toBe(drawing.nodes[0].x + Math.max(...levels[0].kids.map((kid) => widthOf(kid, (text) => text.length * 8))));
  });
});

describe("keepInReach", () => {
  const drawing = { left: 20, right: 1200, top: -300, bottom: 250 };

  it("lets every part be reached and nothing be lost", () => {
    const far = 1e6;
    const [first, last] = [keepInReach({ x: far, y: far }, drawing, 510), keepInReach({ x: -far, y: -far }, drawing, 510)];
    // The start of the tree can come back into view, and so can its far end.
    expect(first.x + drawing.left).toBeLessThan(510);
    expect(first.x + drawing.left).toBeGreaterThan(0);
    expect(last.x + drawing.right).toBeLessThanOrEqual(510);
    // The view's middle is y = 0: the top and the bottom row can both sit there.
    expect([first.y + drawing.top, last.y + drawing.bottom]).toEqual([0, 0]);
  });

  it("leaves alone what is already in reach", () => {
    expect(keepInReach({ x: -100, y: 40 }, drawing, 510)).toEqual({ x: -100, y: 40 });
  });
});
