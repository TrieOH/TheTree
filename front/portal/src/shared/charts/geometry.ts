// The shapes behind the portal's charts, as plain functions of numbers.

export type Point = readonly [x: number, y: number];

const at = ([x, y]: Point) => `${x.toFixed(1)} ${y.toFixed(1)}`;

/**
 * A smooth line through every point that never rises above or dips below them,
 * so a curve can't show a peak that didn't happen (monotone cubic).
 */
export function smoothPath(points: readonly Point[]): string {
  if (points.length === 0) return "";
  const slope = (i: number) => (points[i + 1][1] - points[i][1]) / (points[i + 1][0] - points[i][0]);
  const tangent = points.map((_, i) => {
    if (i === 0 || i === points.length - 1) return 0;
    const [before, after] = [slope(i - 1), slope(i)];
    return before * after <= 0 ? 0 : (2 * before * after) / (before + after);
  });
  let path = `M${at(points[0])}`;
  for (let i = 1; i < points.length; i++) {
    const [[x0, y0], [x1, y1]] = [points[i - 1], points[i]];
    const third = (x1 - x0) / 3;
    path += `C${at([x0 + third, y0 + tangent[i - 1] * third])} ${at([x1 - third, y1 - tangent[i] * third])} ${at([x1, y1])}`;
  }
  return path;
}

/** Straight lines through the points, with rounded corners. */
export function elbowPath(points: readonly Point[], radius = 16): string {
  const toward = (from: Point, to: Point): Point => {
    const length = Math.hypot(to[0] - from[0], to[1] - from[1]) || 1;
    const step = Math.min(radius, length / 2) / length;
    return [from[0] + (to[0] - from[0]) * step, from[1] + (to[1] - from[1]) * step];
  };
  const inner = points
    .slice(1, -1)
    .map((corner, i) => `L${at(toward(corner, points[i]))}Q${at(corner)} ${at(toward(corner, points[i + 2]))}`);
  return `M${at(points[0])}${inner.join("")}L${at(points[points.length - 1])}`;
}

/** Where a duration sits between `min` and `max` on a log scale, 0 to 1. */
export function logShare(ms: number, min = 1, max = 10_000): number {
  const share = Math.log(Math.max(ms, min) / min) / Math.log(max / min);
  return Math.min(1, Math.max(0, share));
}

/** The smallest round number at or above `value`, for the top of an axis. */
export function niceCeil(value: number): number {
  if (value <= 10) return 10;
  const unit = 10 ** Math.floor(Math.log10(value));
  return [1, 1.5, 2, 3, 4, 5, 6, 8, 10].map((n) => n * unit).find((n) => n >= value)!;
}

export interface Tile<T> {
  item: T;
  x: number;
  y: number;
  width: number;
  height: number;
}

/** A treemap: each item gets an area in proportion to its size, as square as it can be. */
export function squarify<T>(items: readonly T[], sizeOf: (item: T) => number, width: number, height: number): Tile<T>[] {
  const total = items.reduce((sum, item) => sum + sizeOf(item), 0);
  if (total === 0) return [];
  const scale = (width * height) / total;
  const queue = [...items].sort((a, b) => sizeOf(b) - sizeOf(a)).map((item) => ({ item, area: sizeOf(item) * scale }));
  const tiles: Tile<T>[] = [];
  let [x, y, w, h] = [0, 0, width, height];

  const worst = (row: readonly { area: number }[], side: number) => {
    const sum = row.reduce((s, r) => s + r.area, 0);
    return Math.max(...row.map((r) => Math.max((side * side * r.area) / (sum * sum), (sum * sum) / (side * side * r.area))));
  };

  while (queue.length > 0) {
    const side = Math.min(w, h);
    const row = [queue.shift()!];
    while (queue.length > 0 && worst([...row, queue[0]], side) <= worst(row, side)) row.push(queue.shift()!);
    const thickness = row.reduce((sum, r) => sum + r.area, 0) / side;
    let along = 0;
    for (const { item, area } of row) {
      const length = area / thickness;
      tiles.push(
        w >= h
          ? { item, x, y: y + along, width: thickness, height: length }
          : { item, x: x + along, y, width: length, height: thickness },
      );
      along += length;
    }
    if (w >= h) {
      x += thickness;
      w -= thickness;
    } else {
      y += thickness;
      h -= thickness;
    }
  }
  return tiles;
}
