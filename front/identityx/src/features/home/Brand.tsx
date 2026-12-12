import logos from "./logos.svg?url";

export function Logo({
  name,
  size = 18,
  className,
}: {
  name: "React" | "TypeScript" | "Solid" | "Go" | "GitHub" | "Google";
  size?: number;
  className?: string;
}) {
  return (
    <svg
      aria-hidden="true"
      className={className}
      width={size}
      height={size}
      fill="currentColor"
    >
      <use href={`${logos}#${name.toLowerCase()}`} />
    </svg>
  );
}

export function Mark({ className }: { className?: string }) {
  return (
    <svg
      aria-hidden="true"
      className={className}
      width="34"
      height="32"
      viewBox="0 0 34 32"
      fill="currentColor"
    >
      <path d="M0 2h9.5L19 15l-5 6zm15.4 20.7 5.1-6.1L31.1 30h-9.8zM0 30l10-12.4 4.8 6.1L9.6 30z" />
      <path fill="var(--accent)" d="M16.8 10.2 23.3 2H33l-11.4 14z" />
    </svg>
  );
}

export function Brand() {
  return (
    <a
      href="#top"
      className="flex items-center gap-1.5 font-heading text-[22px] font-bold leading-[normal] tracking-[-0.06em] hover:text-accent home-md:gap-2 home-md:text-[27px]"
    >
      <Mark className="max-[861px]:w-7" />
      IdentityX
    </a>
  );
}

export function HeroMark() {
  return (
    <div
      className="ix-digital mb-3.25 flex h-9.75 w-full items-center justify-center home-sm:mb-[clamp(8px,1.55svh,16px)] home-sm:h-[clamp(40px,5.5svh,56px)]"
      aria-hidden="true"
    >
      <Mark className="h-full w-auto drop-shadow-[0_0_14px_#ff941c65]" />
    </div>
  );
}
