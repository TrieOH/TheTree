import { useEffect, useRef } from "react";
import {
  createGlyphField,
  type GlyphFieldHandle,
  type GlyphFieldOptions,
} from "#/shared/lib/glyph-field/glyph-field";
import { watchCssColor } from "#/shared/lib/theme-color";

type GlyphFieldProps = Omit<GlyphFieldOptions, "color" | "accentColor"> & {
  className?: string;
};

// React wrapper around the framework-agnostic engine in lib/glyph-field.
// Colors follow the theme's --foreground and --accent.
export function GlyphField({ className, ...options }: GlyphFieldProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const handleRef = useRef<GlyphFieldHandle | null>(null);
  const optionsRef = useRef(options);
  optionsRef.current = options;

  useEffect(() => {
    if (!canvasRef.current) return;
    const handle = createGlyphField(canvasRef.current, optionsRef.current);
    handleRef.current = handle;
    const stopColor = watchCssColor("--foreground", (color) =>
      handle.update({ color }),
    );
    const stopAccent = watchCssColor("--accent", (accentColor) =>
      handle.update({ accentColor }),
    );
    return () => {
      stopColor();
      stopAccent();
      handle.destroy();
      handleRef.current = null;
    };
  }, []);

  useEffect(() => {
    handleRef.current?.update(options);
  });

  return (
    <div className={className} aria-hidden="true">
      <canvas ref={canvasRef} className="block h-full w-full" />
    </div>
  );
}
