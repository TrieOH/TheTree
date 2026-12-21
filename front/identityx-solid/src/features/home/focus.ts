export function focusIndex(
  key: string,
  current: number,
  count: number,
  horizontal = false,
) {
  const positions = new Map([
    ["Home", 0],
    ["End", count - 1],
    [horizontal ? "ArrowRight" : "ArrowDown", (current + 1) % count],
    [horizontal ? "ArrowLeft" : "ArrowUp", (current + count - 1) % count],
  ]);
  return positions.get(key);
}
