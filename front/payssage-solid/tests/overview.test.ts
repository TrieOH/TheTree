import { describe, expect, test } from "bun:test";
import type { Seller } from "@trieoh/payssage-api/schemas";
import {
  notificationActions,
  notificationLink,
  notificationTexts,
} from "../src/features/notifications/model/notification";
import { attentionList } from "../src/features/overview/model/attention";
import { dateText } from "../src/shared/lib/dates";

const seller = (changes: Partial<Seller>) =>
  ({
    connected: true,
    ready: true,
    paused: false,
    revoked_at: null,
    ...changes,
  }) as Seller;
const nothing = { disputes: [], moreDisputes: false, sellers: [], failing: [] };

describe("what needs someone", () => {
  test("a wallet in order has nothing", () => {
    expect(
      attentionList({
        ...nothing,
        // Paused and signing up are choices, not problems.
        sellers: [
          seller({}),
          seller({ paused: true }),
          seller({ connected: false, ready: false }),
        ],
      }),
    ).toEqual([]);
  });
  test("disputes come first, with the nearest deadline", () => {
    const near = "2027-01-02T12:00:00Z";
    const [first, second, third] = attentionList({
      disputes: [
        { respond_by: "2027-01-09T12:00:00Z" },
        { respond_by: null },
        { respond_by: near },
      ],
      moreDisputes: false,
      sellers: [seller({ connected: false, revoked_at: near })],
      failing: [{ id: "e1", name: "Loja" }],
    });
    expect(first.title).toBe("3 disputas abertas");
    expect(first.detail).toContain(dateText(near));
    expect(second.title).toBe("1 vendedor precisa conectar");
    expect(second.link).toEqual({
      to: "/admin/sellers",
      search: { state: "lost" },
    });
    expect(third.link).toEqual({
      to: "/admin/webhooks",
      search: { endpoint: "e1" },
    });
  });
  test("a full page of disputes is not the whole count", () => {
    const [item] = attentionList({
      ...nothing,
      disputes: Array.from({ length: 20 }, () => ({ respond_by: null })),
      moreDisputes: true,
    });
    expect(item.title).toBe("Mais de 20 disputas abertas");
  });
});

describe("notifications", () => {
  test("each notification that opens a page says which", () => {
    for (const kind of Object.keys(
      notificationTexts,
    ) as (keyof typeof notificationTexts)[]) {
      const opens = [
        { wallet_id: "w1", name: "Loja" },
        { organization_id: "o1", name: "Equipe" },
      ].some((details) =>
        notificationLink({ kind, reference_id: "r1", details }),
      );
      expect([kind, Boolean(notificationActions[kind])]).toEqual([kind, opens]);
    }
  });
});
