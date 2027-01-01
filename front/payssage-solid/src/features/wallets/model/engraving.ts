const WIDTH = 540;
const HEIGHT = 150;
const NODES = 4;

/** Repeatable numbers from 0 to 1, always the same ones for the same ID. */
function numbersFrom(id: string) {
  let seed = 0;
  for (const letter of id)
    seed = (Math.imul(seed, 31) + letter.charCodeAt(0)) >>> 0;
  return () => {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    return seed / 2 ** 32;
  };
}

/**
 * The wallet's own guilloche, the line work engraved on banknotes: lines spread
 * between two waves, pinching wherever the waves cross. It only depends on the
 * ID, so it survives renames and sorting.
 */
export function engraving(id: string, lines = 30) {
  const number = numbersFrom(id);
  const step = WIDTH / (NODES - 1);
  const wave = (phase: number) =>
    Array.from({ length: NODES }, (_, i) => ({
      y:
        HEIGHT / 2 + ((i + phase) % 2 ? 1 : -1) * HEIGHT * (0.2 + number() / 2),
      lean: (number() - 0.5) * HEIGHT,
    }));
  const phase = number() > 0.5 ? 1 : 0;
  const from = wave(phase);
  const to = wave(phase + (number() > 0.35 ? 1 : 0));

  return Array.from({ length: lines }, (_, line) => {
    const share = line / (lines - 1);
    const points = from.map((start, i) => ({
      x: i * step,
      y: start.y + (to[i].y - start.y) * share,
      lean: start.lean + (to[i].lean - start.lean) * share,
    }));
    return points.reduce((path, point, i) => {
      const y = point.y.toFixed(1);
      if (i === 0) return `M0 ${y}`;
      const last = points[i - 1];
      const leave = `${(last.x + step / 2).toFixed(0)} ${(last.y + last.lean / 2).toFixed(1)}`;
      const arrive = `${(point.x - step / 2).toFixed(0)} ${(point.y - point.lean / 2).toFixed(1)}`;
      return `${path}C${leave} ${arrive} ${point.x} ${y}`;
    }, "");
  }).join("");
}
