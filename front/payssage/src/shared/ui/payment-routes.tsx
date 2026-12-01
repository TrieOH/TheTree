import { useEffect, useRef } from "react";
import { createPaymentRoutes } from "#/shared/lib/payment-routes/payment-routes";
import { watchCssColor } from "#/shared/lib/theme-color";
import { cn } from "#/shared/lib/utils";

const brl = new Intl.NumberFormat("pt-BR", {
  style: "currency",
  currency: "BRL",
});

type PaymentRoutesProps = {
  className?: string;
  canvasClassName?: string;
};

// React wrapper around the framework-agnostic engine in lib/payment-routes.
// The balance and count are written straight to the DOM every frame, so
// nothing re-renders while it runs.
export function PaymentRoutes({
  className,
  canvasClassName,
}: PaymentRoutesProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const balanceRef = useRef<HTMLParagraphElement>(null);
  const countRef = useRef<HTMLSpanElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    let lastCount = -1;
    const handle = createPaymentRoutes(canvas, {
      font: `12px ${getComputedStyle(canvas).fontFamily}`,
      onTick: (balance, count, settling) => {
        const el = balanceRef.current;
        if (el) {
          el.textContent = brl.format(balance);
          el.classList.toggle("text-accent", settling);
        }
        if (countRef.current && count !== lastCount) {
          lastCount = count;
          countRef.current.textContent = `${count} ${count === 1 ? "payment" : "payments"}`;
        }
      },
    });
    const stops = [
      watchCssColor("--foreground", (color) => handle.update({ color })),
      watchCssColor("--accent", (accentColor) =>
        handle.update({ accentColor }),
      ),
      watchCssColor("--background", (backgroundColor) =>
        handle.update({ backgroundColor }),
      ),
    ];
    return () => {
      for (const stop of stops) stop();
      handle.destroy();
    };
  }, []);

  return (
    <div className={cn("font-heading", className)} aria-hidden="true">
      <div className="flex items-baseline justify-between text-[13px] text-muted-foreground tabular-nums">
        <span>Balance</span>
        <span ref={countRef}>0 payments</span>
      </div>
      <p
        ref={balanceRef}
        className="mt-0.5 mb-1.5 font-medium tracking-tight tabular-nums max-lg:text-[2.375rem] lg:text-5xl"
      >
        {brl.format(0)}
      </p>
      <canvas
        ref={canvasRef}
        className={cn("block w-full max-lg:h-50 lg:h-70", canvasClassName)}
      />
    </div>
  );
}
