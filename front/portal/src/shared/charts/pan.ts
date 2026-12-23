export interface Offset {
  x: number;
  y: number;
}

export interface Extent {
  left: number;
  right: number;
  top: number;
  bottom: number;
}

const clamp = (value: number, low: number, high: number) => Math.min(Math.max(value, Math.min(low, high)), Math.max(low, high));

/**
 * Keeps a drawing that is being dragged around on its paper: any part of it
 * can be brought to the middle of the view, and it can't be lost. The drawing
 * is placed from the left edge, halfway down.
 */
export function keepInReach(at: Offset, drawing: Extent, viewWidth: number, margin = 60): Offset {
  return {
    x: clamp(at.x, Math.min(0, viewWidth - drawing.right - margin), margin - Math.min(0, drawing.left)),
    y: clamp(at.y, -drawing.bottom, -drawing.top),
  };
}
