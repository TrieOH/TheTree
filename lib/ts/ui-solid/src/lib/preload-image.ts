/** Pictures kept at hand, so a page opened again draws them at once. */
const kept = new Map<string, { image: HTMLImageElement; ready: Promise<void> }>();
const KEPT_LIMIT = 100;

/**
 * Downloads and decodes a picture before anything shows it, so it is drawn
 * together with the page around it. Never rejects: whoever shows the picture
 * deals with one that does not load.
 */
export function preloadImage(src: string): Promise<void> {
  if (typeof Image === "undefined") return Promise.resolve();
  const known = kept.get(src);
  if (known) return known.ready;

  const image = new Image();
  image.src = src;
  const ready = Promise.resolve()
    .then(() => image.decode())
    .catch(() => {
      // Asked for again next time: it may have been a passing failure.
      kept.delete(src);
    });
  kept.set(src, { image, ready });

  if (kept.size > KEPT_LIMIT) {
    const [oldest] = kept.keys();
    kept.delete(oldest);
  }
  return ready;
}
