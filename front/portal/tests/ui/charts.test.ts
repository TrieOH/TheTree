import { describe, expect, it } from "vitest";
import { elbowPath, logShare, niceCeil, smoothPath, squarify, type Point } from "../../src/shared/charts/geometry";

describe("chart geometry", () => {
  it("draws a curve that stays between its points", () => {
    const points: Point[] = [[0, 100], [10, 100], [20, 0], [30, 90], [40, 100]];
    const numbers = [...smoothPath(points).matchAll(/(-?[\d.]+) (-?[\d.]+)/g)].map((m) => Number(m[2]));
    expect(Math.min(...numbers)).toBe(0);
    expect(Math.max(...numbers)).toBe(100);
    expect(smoothPath([])).toBe("");
  });

  it("rounds corners without passing the middle of a short line", () => {
    expect(elbowPath([[0, 0], [0, 10], [100, 10]], 16)).toBe("M0.0 0.0L0.0 5.0Q0.0 10.0 16.0 10.0L100.0 10.0");
    expect(elbowPath([[0, 0], [5, 5]])).toBe("M0.0 0.0L5.0 5.0");
  });

  it("puts durations on a log scale and keeps them on it", () => {
    expect(logShare(100)).toBeCloseTo(0.5);
    expect(logShare(0.2)).toBe(0);
    expect(logShare(60_000)).toBe(1);
  });

  it("rounds an axis up to a number people read", () => {
    expect([0, 7, 126, 820, 1836].map(niceCeil)).toEqual([10, 10, 150, 1000, 2000]);
  });

  it("gives every item its share of the area, inside the box", () => {
    const tiles = squarify([1, 6, 3], (n) => n, 200, 100);
    expect(tiles.map((t) => t.item)).toEqual([6, 3, 1]);
    for (const tile of tiles) {
      expect(tile.width * tile.height).toBeCloseTo(tile.item * 2000);
      expect(tile.x + tile.width).toBeLessThanOrEqual(200.001);
      expect(tile.y + tile.height).toBeLessThanOrEqual(100.001);
    }
    expect(squarify([], () => 1, 10, 10)).toEqual([]);
  });
});
