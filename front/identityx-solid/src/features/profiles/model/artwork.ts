// Stable across filtering, sorting and project renames. Each pattern uses a
// single compound path, irrespective of the number of contour lines.
function artworkSeed(id: string) {
  let seed = 0;
  for (const letter of id)
    seed = (Math.imul(seed, 31) + letter.charCodeAt(0)) >>> 0;
  return seed;
}

function hueFor(seed: number) {
  return [257, 172, 302, 28, 207, 340, 85][seed % 7];
}

export function artwork(id: string) {
  const seed = artworkSeed(id);
  const hue = hueFor(seed);
  const crest = 108 + (seed % 84);
  const offset = seed % 52;
  const bend = ((seed >>> 8) % 90) - 45;
  const d = Array.from({ length: 27 }, (_, i) => {
    const y = 12 + i * 3.9;
    return `M0 ${y} C${crest} ${y + offset} ${crest - 20} ${-108 + i * 7 + bend} 320 ${y - 62 + offset - bend}`;
  }).join("");
  return { hue, d };
}
