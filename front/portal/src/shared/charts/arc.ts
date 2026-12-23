/** A piece of a circle, clockwise from `from` to `to` (0 to 1, 0 at the top). */
export function arcPath(center: number, radius: number, from: number, to: number): string {
  const at = (share: number) => {
    const angle = share * 2 * Math.PI;
    return `${(center + Math.sin(angle) * radius).toFixed(1)} ${(center - Math.cos(angle) * radius).toFixed(1)}`;
  };
  return `M${at(from)}A${radius} ${radius} 0 ${to - from > 0.5 ? 1 : 0} 1 ${at(to)}`;
}
