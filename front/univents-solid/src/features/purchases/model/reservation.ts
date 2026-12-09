/** Invalid deadlines stay unknown; the server remains authoritative about status. */
export function reservationSeconds(
  expiresAt: string,
  now: number,
): number | null {
  const deadline = Date.parse(expiresAt);
  return Number.isFinite(deadline)
    ? Math.max(0, Math.ceil((deadline - now) / 1000))
    : null;
}

export function reservationClock(seconds: number): string {
  return `${Math.floor(seconds / 60)
    .toString()
    .padStart(2, "0")}:${(seconds % 60).toString().padStart(2, "0")}`;
}
