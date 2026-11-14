import { useRef, useState } from "react";
import type { PointerEvent as ReactPointerEvent } from "react";

/** Result of a finished touch gesture. */
export type Gesture = "left" | "right" | "tap" | null;

/** Horizontal distance (px) a swipe must travel to count. */
export const SWIPE_DISTANCE = 80;
/** Max movement (px) and duration (ms) of a tap. */
const TAP_SLOP = 10;
const TAP_MS = 300;

/**
 * Classifies a finished gesture from its total movement and duration.
 * A swipe must be mostly horizontal so vertical scrolling of long answers never rates a card.
 *
 * @param dx horizontal movement in px (positive = right).
 * @param dy vertical movement in px.
 * @param ms gesture duration in ms.
 * @returns "left"/"right" for a swipe, "tap" for a short still touch, otherwise null.
 */
export function classifyGesture(dx: number, dy: number, ms: number): Gesture {
  const ax = Math.abs(dx);
  const ay = Math.abs(dy);
  if (ax <= TAP_SLOP && ay <= TAP_SLOP && ms <= TAP_MS) return "tap";
  if (ax >= SWIPE_DISTANCE && ax > ay * 1.5) return dx > 0 ? "right" : "left";
  return null;
}

/** Options of useSwipe. */
export interface SwipeOptions {
  /** Whether horizontal swipes are allowed (e.g. only once the answer is shown). */
  swipeEnabled: boolean;
  /** Called with the classified gesture when a touch ends. */
  onGesture: (g: Exclude<Gesture, null>) => void;
}

/**
 * Tracks touch/pen gestures on an element. Mouse input is ignored so desktop
 * text selection and clicks keep working; desktop uses the keyboard and buttons.
 *
 * @returns the live horizontal drag offset (for visual feedback) and pointer handlers.
 */
export function useSwipe({ swipeEnabled, onGesture }: SwipeOptions) {
  const start = useRef<{ x: number; y: number; t: number; id: number } | null>(null);
  const [dx, setDx] = useState(0);

  /** Clears the gesture in progress. */
  const reset = () => {
    start.current = null;
    setDx(0);
  };

  const handlers = {
    onPointerDown: (e: ReactPointerEvent) => {
      if (e.pointerType === "mouse") return;
      start.current = { x: e.clientX, y: e.clientY, t: e.timeStamp, id: e.pointerId };
    },
    onPointerMove: (e: ReactPointerEvent) => {
      const s = start.current;
      if (!s || s.id !== e.pointerId || !swipeEnabled) return;
      const mx = e.clientX - s.x;
      // Follow the finger only while the motion is mostly horizontal.
      if (Math.abs(mx) > Math.abs(e.clientY - s.y)) setDx(mx);
    },
    onPointerUp: (e: ReactPointerEvent) => {
      const s = start.current;
      if (!s || s.id !== e.pointerId) return;
      const g = classifyGesture(e.clientX - s.x, e.clientY - s.y, e.timeStamp - s.t);
      reset();
      if (g === "tap" || (g && swipeEnabled)) onGesture(g);
    },
    // The browser took over (e.g. vertical scroll): drop the gesture.
    onPointerCancel: reset,
  };
  return { dx: swipeEnabled ? dx : 0, handlers };
}

/** Short haptic tick where supported (Android Chrome); a no-op elsewhere. */
export function haptic(ms = 12): void {
  if (typeof navigator !== "undefined" && typeof navigator.vibrate === "function") {
    navigator.vibrate(ms);
  }
}

/** Whether the user asked the OS for reduced motion. */
export function prefersReducedMotion(): boolean {
  return typeof window !== "undefined" && typeof window.matchMedia === "function"
    ? window.matchMedia("(prefers-reduced-motion: reduce)").matches
    : false;
}
