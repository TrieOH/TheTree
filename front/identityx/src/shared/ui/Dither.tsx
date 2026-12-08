import { useEffect, useRef, useState } from "react";
import {
  createDither,
  type DitherHandle,
  type DitherOptions,
} from "@/shared/lib/dither/dither";
import { watchCssColor } from "@/shared/lib/dither/theme-color";
import { cn } from "@/shared/lib/utils";

type DitherProps = DitherOptions & {
  className?: string;
  // CSS variable to take the wave color from, e.g. "--foreground".
  // Follows theme changes and overrides waveColor.
  waveColorVar?: string;
};

// React wrapper around the framework-agnostic engine in lib/dither.
export function Dither({ className, waveColorVar, ...rest }: DitherProps) {
  const [themeColor, setThemeColor] = useState<string>();
  const options = themeColor ? { ...rest, waveColor: themeColor } : rest;
  const containerRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const handleRef = useRef<DitherHandle | null>(null);
  const optionsRef = useRef(options);
  optionsRef.current = options;

  useEffect(() => {
    if (!containerRef.current || !canvasRef.current) return;
    handleRef.current = createDither(
      containerRef.current,
      canvasRef.current,
      optionsRef.current,
    );
    return () => {
      handleRef.current?.destroy();
      handleRef.current = null;
    };
  }, []);

  useEffect(() => {
    if (!waveColorVar) return;
    return watchCssColor(waveColorVar, setThemeColor);
  }, [waveColorVar]);

  useEffect(() => {
    handleRef.current?.update(options);
  });

  return (
    <div
      ref={containerRef}
      className={cn("relative h-full w-full overflow-hidden", className)}
      aria-hidden="true"
    >
      <canvas
        ref={canvasRef}
        className="absolute inset-0 block h-full w-full"
      />
    </div>
  );
}
