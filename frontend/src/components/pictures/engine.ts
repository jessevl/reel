/**
 * @file engine.ts
 * @description Reel's clay pictures on Frameer's house engine (`@frameer/clay/house`): its `Stage` (rounded prisms, cones,
 * the kit's boxes, cylinders and spheres, blurred contact shadows, a queue drawn back to front, light, halos and glowing
 * screens), its light pass and grain, and the suite's render mode (etch by default: hairlines and hatching). What stays
 * here is Reel's own: the light for an hour and theme (`envAt`: day, dusk or night, dimmer in dark mode, lamps on after
 * dark), Reel's extra colours (colors.ts), and fitting a scene to its box (by extent, or by measuring where it draws).
 * Used by: things.ts, emptyScenes.ts, floatingThings.ts.
 */
import type { ClayPalette } from '@frameer/clay';
// the engine's own modules, not the house index: Reel needs no house objects and no React parts in its picture chunk
import { C30, Stage as HouseStage, type Env as HouseEnv, type Pt2 } from '@frameer/clay/house/stage';
import { grade, grain, needsLightPass, postOnly } from '@frameer/clay/house/light';
import { makeStyle } from '@frameer/clay/house/styles';
import type { RGB } from '@frameer/clay/house/colors';
import type { Colors } from './colors';

export { TAU, circ, hsh, rr, type Pt2 } from '@frameer/clay/house/stage';

/** The light: Frameer's, plus whether lamps are on and the hour it is for. */
export interface Env extends HouseEnv {
  /** Whether lamps are on (dusk, night, and any hour in dark mode). */
  lamps: boolean;
  hour: number;
}

/** The light for an hour (0 to 24) and theme: day from 08:00 to 17:00, dusk around it, night from 20:30 to 06:00. */
export function envAt(hour: number, dark: boolean): Env {
  const night = hour >= 20.5 || hour < 6;
  const dusk = !night && (hour >= 17 || hour < 8);
  const base = { night, dusk, dark, hour, time: night ? ('night' as const) : dusk ? ('dusk' as const) : ('day' as const), candles: false, t: 0 };
  const ambient: RGB = night ? (dark ? [62, 60, 82] : [84, 82, 108]) : dusk ? (dark ? [96, 92, 112] : [214, 206, 214]) : dark ? [118, 112, 128] : [255, 255, 255];
  return { ...base, ambient, lamps: night || dusk || dark };
}

/** Frameer's stage with Reel's light, Reel's colours and the theme's clay palette. */
export type Stage = HouseStage & { readonly env: Env; readonly col: Colors; readonly pal: ClayPalette };

/** A stage on `c` at origin (ox, oy) and scale s, in the suite's render mode (Frameer's default). */
export function stageFor(c: CanvasRenderingContext2D, ox: number, oy: number, s: number, pal: ClayPalette, env: Env, col: Colors, dpr: number): Stage {
  // 'rich' keeps every colour as Reel chose it; the render mode (etch) comes with the style
  const st = new HouseStage(c, ox, oy, s, env, makeStyle('rich', col), col, dpr);
  return Object.assign(st, { pal }) as Stage;
}

function makeCanvas(w: number, h: number): HTMLCanvasElement {
  const cv = document.createElement('canvas');
  cv.width = Math.max(1, w);
  cv.height = Math.max(1, h);
  return cv;
}

/** A scene's extent in its own units: plan bounds, the top, and how far below the floor its base reaches. */
export interface Extent {
  x0: number;
  y0: number;
  x1: number;
  y1: number;
  /** The highest point. */
  zt: number;
  /** The lowest point (a slab under the floor), as a negative z. */
  zb: number;
}

/** The origin and scale that fit an extent in w x h with `pad` pixels around it, centred or against the right edge. */
export function fitExtent(e: Extent, w: number, h: number, pad: number, align: 'center' | 'right' = 'center'): { ox: number; oy: number; s: number } {
  const l = (e.x0 - e.y1) * C30;
  const r = (e.x1 - e.y0) * C30;
  const t = (e.x0 + e.y0) / 2 - e.zt;
  const b = (e.x1 + e.y1) / 2 - e.zb;
  const s = Math.max(0.01, Math.min((w - pad * 2) / (r - l), (h - pad * 2) / (b - t)));
  const ox = align === 'right' ? w - pad - r * s : w / 2 - ((l + r) / 2) * s;
  const oy = h / 2 - ((t + b) / 2) * s;
  return { ox, oy, s };
}

/**
 * Draws a scene into an offscreen canvas at the device's pixels, runs Frameer's light pass and grain, and lays the soft
 * shadow it rests on behind it. `base` is the plan outline of that shadow (a slab or a floor), or null for none.
 */
export function render(
  w: number,
  h: number,
  dpr: number,
  pal: ClayPalette,
  env: Env,
  col: Colors,
  fit: { ox: number; oy: number; s: number },
  draw: (st: Stage) => readonly Pt2[] | null,
): HTMLCanvasElement {
  const cv = makeCanvas(Math.round(w * dpr), Math.round(h * dpr));
  const c = cv.getContext('2d');
  if (!c) return cv;
  c.scale(dpr, dpr);
  const st = stageFor(c, fit.ox, fit.oy, fit.s, pal, env, col, dpr);
  const base = draw(st);
  st.flush();
  const out = needsLightPass(st) ? grade(cv, st, makeCanvas) : postOnly(cv, st);
  grain(out, env.dark ? 0.025 : 0.03, makeCanvas);
  if (base) {
    const g = out.getContext('2d');
    if (g) {
      g.save();
      g.setTransform(dpr, 0, 0, dpr, 0, 0);
      g.globalCompositeOperation = 'destination-over';
      if ('filter' in g) g.filter = `blur(${0.16 * fit.s}px)`;
      g.fillStyle = env.dark ? 'rgba(0,0,0,.55)' : 'rgba(70,48,28,.2)';
      g.fill(st.path(base.map((p) => [p[0] + 0.12, p[1] + 0.12, -0.24] as const)));
      g.restore();
    }
  }
  return out;
}

/** A drawing's screen outline in its own units (scale 1, origin 0), as measured from a probe render. */
export interface Bounds2 {
  x0: number;
  y0: number;
  x1: number;
  y1: number;
}

/**
 * Measures where a scene actually draws: renders it once into a probe canvas fitted by its extent, and reads the
 * outline of its visible pixels back into scene units. Null where pixels cannot be read (tests without a canvas).
 */
export function measure(ext: Extent, pal: ClayPalette, env: Env, col: Colors, draw: (st: Stage) => readonly Pt2[] | null): Bounds2 | null {
  const W = 480;
  const H = 360;
  const fit = fitExtent(ext, W, H, 40);
  try {
    const cv = render(W, H, 1, pal, env, col, fit, draw);
    const c = cv.getContext('2d');
    if (!c) return null;
    const data = c.getImageData(0, 0, cv.width, cv.height).data;
    let x0 = Infinity;
    let y0 = Infinity;
    let x1 = -Infinity;
    let y1 = -Infinity;
    for (let y = 0; y < cv.height; y++) {
      for (let x = 0; x < cv.width; x++) {
        if (data[(y * cv.width + x) * 4 + 3] > 40) {
          if (x < x0) x0 = x;
          if (x > x1) x1 = x;
          if (y < y0) y0 = y;
          if (y > y1) y1 = y;
        }
      }
    }
    if (!Number.isFinite(x0)) return null;
    return { x0: (x0 - fit.ox) / fit.s, y0: (y0 - fit.oy) / fit.s, x1: (x1 + 1 - fit.ox) / fit.s, y1: (y1 + 1 - fit.oy) / fit.s };
  } catch {
    return null;
  }
}

/** The origin and scale that centre measured bounds in w x h with `pad` pixels around them. */
export function fitBounds(b: Bounds2, w: number, h: number, pad: number): { ox: number; oy: number; s: number } {
  const s = Math.max(0.01, Math.min((w - pad * 2) / (b.x1 - b.x0), (h - pad * 2) / (b.y1 - b.y0)));
  return { ox: w / 2 - ((b.x0 + b.x1) / 2) * s, oy: h / 2 - ((b.y0 + b.y1) / 2) * s, s };
}
