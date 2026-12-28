const TAU = Math.PI * 2;
// Light levels control both the silhouette of each character and its ink.
const asciiInk = [
  [
    "#553019",
    "#79441c",
    "#975017",
    "#b05c12",
    "#d47710",
    "#eb8b16",
    "#ffa627",
    "#ffbd50",
    "#ffd27c",
    "#ffe3a8",
    "#fff0cd",
  ],
  [
    "#edd8bd",
    "#eec48e",
    "#eab15c",
    "#ea9e36",
    "#e58a12",
    "#da7900",
    "#c86900",
    "#ae5604",
    "#944307",
    "#773508",
    "#572500",
  ],
];
const asciiRamp = ".:-=+ox%&#@";
function glyph(
  ctx: CanvasRenderingContext2D,
  ink: string[],
  level: number,
  x: number,
  y: number,
) {
  if (level < 0) return;
  const index = Math.min(10, level | 0);
  ctx.fillStyle = ink[index];
  ctx.fillText(asciiRamp[index], x, y);
}
// Build a relief from the same SVG paths used in the header. No image is
// displayed on the coin. The height and its derivatives define the surface.
async function mint() {
  const size = 256;
  const img = new Image();
  img.src = "/giro.svg";
  await img.decode();
  const sheet = document.createElement("canvas");
  sheet.width = sheet.height = size;
  const brush = sheet.getContext("2d")!;
  brush.filter = "blur(2.25px)";
  brush.drawImage(img, 59, 59, 138, 138);
  const mask = brush.getImageData(0, 0, size, size).data;
  const heights = new Float32Array(size * size);
  const samples = [];
  for (let row = 0; row < size; row++)
    for (let col = 0; col < size; col++) {
      const x = (col - 128) / 126,
        y = (row - 128) / 126,
        r = Math.hypot(x, y);
      const i = row * size + col;
      const raised = mask[4 * i + 3] / 255;
      const rim = Math.max(0, 1 - Math.abs(r - 0.946) / 0.045);
      const bead =
        r > 0.782 && r < 0.87
          ? Math.max(0, Math.sin(Math.atan2(y, x) * 52)) ** 2
          : 0;
      heights[i] = 0.112 + 0.079 * raised + 0.036 * rim + 0.016 * bead;
    }
  // Store position, normal and finish for each sample. Both faces share
  // the same die, so only the one facing the camera needs to be projected.
  for (let row = 2; row < size - 1; row++)
    for (let col = 2; col < size - 1; col++) {
      const x = (col - 128) / 126,
        y = (row - 128) / 126,
        r = Math.hypot(x, y);
      if (r > 1) continue;
      const i = row * size + col,
        nx = (heights[i - 1] - heights[i + 1]) * 63,
        ny = (heights[i - size] - heights[i + size]) * 63;
      const len = Math.hypot(nx, ny, 1);
      const raised = mask[4 * i + 3] / 255;
      const base = r > 0.9 ? 6.2 : r > 0.78 ? 2.4 : r > 0.74 ? 6.6 : 1.9;
      samples.push(
        x,
        y,
        heights[i],
        nx / len,
        ny / len,
        1 / len,
        base + 6.3 * raised,
      );
    }
  // Reeded edge, with narrow polished rails at the ends.
  for (let k = 0; k < 640; k++) {
    const a = (k * TAU) / 640,
      groove = Math.cos(a * 48),
      n = a + 0.6 * Math.sin(a * 48);
    for (let band = -14; band <= 14; band++) {
      const rail = Math.abs(band) > 11;
      const radius = rail ? 1.002 : 0.99 + 0.009 * groove;
      samples.push(
        radius * Math.cos(a),
        radius * Math.sin(a),
        band * 0.008,
        Math.cos(n),
        Math.sin(n),
        0,
        rail ? 7 : 4.0 + 3.6 * groove,
      );
    }
  }
  return new Float32Array(samples);
}
export async function createCoin() {
  const points = await mint();
  let depth: Float32Array, tone: Float32Array;
  return (
    ctx: CanvasRenderingContext2D,
    size: number,
    t: number,
    mx: number,
    my: number,
    light: boolean,
  ) => {
    const radius = size * 0.435;
    const dx = Math.max(3.1, radius / 57),
      dy = dx * 1.32;
    const cols = Math.ceil((2.16 * radius) / dx),
      rows = Math.ceil((2.16 * radius) / dy);
    const count = 4 * cols * rows;
    if (depth?.length !== count) {
      depth = new Float32Array(count);
      tone = new Float32Array(count);
    }
    depth.fill(-10);
    const yaw = -0.69 + (t * TAU) / 6 + mx * 0.64,
      pitch = -0.16 + 0.085 * Math.sin(t * 1.5) + my * 0.48;
    const side = Math.cos(yaw) < 0 ? -1 : 1;
    const ca = side * Math.cos(yaw),
      sa = side * Math.sin(yaw),
      cb = Math.cos(pitch),
      sb = Math.sin(pitch);
    const roll = -0.17 + 0.05 * Math.cos(t),
      cr = Math.cos(roll),
      sr = Math.sin(roll);
    for (let k = 0; k < points.length; k += 7) {
      const x = points[k],
        y = points[k + 1],
        z = points[k + 2];
      const rx = x * ca + z * sa,
        rz = z * ca - x * sa;
      const ry = y * cb - rz * sb,
        d = y * sb + rz * cb;
      const scale = (radius * 2 * 9) / (9 - d);
      const col = Math.floor(cols + ((cr * rx - sr * ry) * scale) / dx);
      const row = Math.floor(rows + ((sr * rx + cr * ry) * scale) / dy);
      if (col < 0 || col >= cols * 2 || row < 0 || row >= rows * 2) continue;
      const i = row * 2 * cols + col;
      if (d < depth[i]) continue;
      depth[i] = d;
      const nx = points[k + 3] * ca + points[k + 5] * sa,
        nz = points[k + 5] * ca - points[k + 3] * sa;
      const ny = points[k + 4] * cb - nz * sb;
      const diffuse =
        nx * 0.45 - ny * 0.8 + (nz * cb + points[k + 4] * sb) * 0.39;
      const shine = Math.exp(
        -24 * (rx + 0.32 * ry - 0.73 * Math.sin(yaw * 2)) ** 2,
      );
      tone[i] =
        points[k + 6] +
        3.3 * diffuse +
        2.6 * shine -
        1.25 * ry +
        0.5 * rx -
        0.68;
    }
    ctx.font = `bold ${dx * 1.57}px monospace`;
    const ink = asciiInk[+light],
      offsets = [0, 1, 2 * cols, 2 * cols + 1];
    for (let j = 0; j < rows; j++)
      for (let i = 0; i < cols; i++) {
        const index = 4 * j * cols + 2 * i;
        let sum = 0,
          n = 0;
        for (const offset of offsets) {
          if (depth[index + offset] > -10) {
            sum += tone[index + offset];
            n++;
          }
        }
        if (n)
          glyph(
            ctx,
            ink,
            Math.max(0.4, sum / n),
            size / 2 + (i - cols / 2) * dx,
            size / 2 + (j - rows / 2 + 0.8) * dy,
          );
      }
  };
}
