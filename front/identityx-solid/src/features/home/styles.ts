import { cva } from "class-variance-authority";

export const pageRow = "mx-(--gutter) flex items-center justify-between";
export const contentWidth =
  "mx-auto w-[calc(100%-40px)] max-w-[1112px] home-sm:w-9/10";
export const section = `${contentWidth} scroll-mt-6 py-[clamp(66px,7.5vw,108px)]`;
export const sectionHeading =
  "font-heading text-[clamp(36px,4vw,52px)] font-[560] leading-[1.1] tracking-[-0.055em] max-[621px]:text-balance";

export const iconButton =
  "ml-auto flex size-11 shrink-0 items-center justify-center text-muted-foreground hover:text-accent";

export const action = cva(
  "inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-md text-sm leading-[1.15] font-[560] home-xs:gap-2 home-sm:gap-[11px]",
  {
    variants: {
      variant: {
        primary:
          "bg-accent text-accent-foreground hover:bg-[color-mix(in_srgb,var(--color-accent),black_10%)]",
        secondary: "bg-foreground text-background hover:bg-foreground/90",
        outline:
          "border border-input bg-card text-foreground hover:border-foreground/35 hover:bg-foreground/6 hover:text-foreground",
      },
      size: {
        default:
          "min-h-11.5 px-[11px] home-xs:px-[15px] home-sm:min-h-[clamp(44px,5.45svh,52px)] home-sm:px-5.5 home-sm:text-base/[1.15]",
        small:
          "min-h-10.5 px-[17px] max-[621px]:min-h-10 max-[621px]:px-[15px] max-[381px]:px-[11px]",
        form: "min-h-10.5 w-full px-3",
      },
    },
    defaultVariants: { variant: "secondary", size: "default" },
  },
);
