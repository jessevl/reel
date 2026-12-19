/**
 * @file floatingThings.ts
 * @description Single clay things with no slab or floor under them, for the sign-in art where they float around the
 * Reel mark: a popcorn bucket, a film reel, two film cases, a steaming mug and a remote. Each is fitted to its own
 * measured outline, so every box is filled the same way; drawn in the day's light, dimmed in dark mode; cached per
 * size and theme.
 * Used by: Pictures.tsx (FloatingThingCanvas).
 */
import type { ClayPalette } from '@frameer/clay';
import { colorsFor } from './colors';
import { envAt, fitBounds, fitExtent, measure, render, type Bounds2, type Extent, type Stage } from './engine';
import { filmCase, mug, popcorn, reel, remote } from './things';

export const FLOATING_THINGS = ['popcorn', 'reel', 'case', 'case-blue', 'mug', 'remote'] as const;
export type FloatingThing = (typeof FLOATING_THINGS)[number];

/** Each thing drawn about the origin; generous extents, only used to place the probe that measures the real outline. */
const THINGS: Record<FloatingThing, (st: Stage) => void> = {
  popcorn: (st) => popcorn(st, 0, 0, 0, 1),
  reel: (st) => reel(st, 0, 0, 0, 0.22),
  case: (st) => filmCase(st, 0, 0, 0, st.col.coral),
  'case-blue': (st) => filmCase(st, 0, 0, 0, st.col.blueDeep, { facing: 'x' }),
  mug: (st) => mug(st, 0, 0, 0, st.col.sage, true),
  remote: (st) => remote(st, 0, 0, 0),
};

const EXTENT: Extent = { x0: -0.35, y0: -0.35, x1: 0.55, y1: 0.55, zt: 0.6, zb: -0.05 };
const PAD = 4;

/** Draws one thing on a stage; for the picture and the tests. */
export function drawFloatingThing(st: Stage, thing: FloatingThing): void {
  THINGS[thing](st);
  st.flush();
}

const cache = new Map<string, HTMLCanvasElement>();
const outlines = new Map<string, Bounds2 | null>();

/** One floating thing for a box and theme. */
export function floatingThing(w: number, h: number, dpr: number, pal: ClayPalette, thing: FloatingThing): HTMLCanvasElement {
  const key = `${thing}|${w}x${h}@${dpr}|${pal.dark ? 'd' : 'l'}|${pal.coral}`;
  const known = cache.get(key);
  if (known) return known;
  const env = { ...envAt(13, pal.dark) };
  if (pal.dark) env.ambient = [182, 176, 182];
  const col = colorsFor(pal);
  const draw = (st: Stage) => {
    THINGS[thing](st);
    return null;
  };
  const tone = pal.dark ? 'd' : 'l';
  const outlineKey = `${thing}|${tone}`;
  if (!outlines.has(outlineKey)) outlines.set(outlineKey, measure(EXTENT, pal, env, col, draw));
  const outline = outlines.get(outlineKey);
  const fit = outline ? fitBounds(outline, w, h, PAD) : fitExtent(EXTENT, w, h, PAD);
  const out = render(w, h, dpr, pal, env, col, fit, draw);
  if (cache.size > 40) cache.clear();
  cache.set(key, out);
  return out;
}
