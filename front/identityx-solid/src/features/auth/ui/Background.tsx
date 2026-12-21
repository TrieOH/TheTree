/** Home hero look: scanning fingerprints on both sides plus the orange glow. */
export function AuthBackground() {
  return (
    <div aria-hidden="true" class="pointer-events-none absolute inset-0 -z-10 overflow-hidden">
      <div class="absolute inset-0 bg-[radial-gradient(ellipse_55%_280px_at_50%_0,#df801013,transparent)]" />
      <div class="ix-digital ix-digital-brief absolute inset-x-0 top-[18%]" />
    </div>
  );
}
