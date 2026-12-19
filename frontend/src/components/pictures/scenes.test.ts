/**
 * @file scenes.test.ts
 * @description Tests for Reel's clay pictures: the light for the hour and theme, fitting a scene to its box, and that
 * every empty scene and every floating thing draw without errors on a recording stand-in for a canvas.
 * Used by: Vitest.
 */
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { paletteFrom } from '@frameer/clay';
import { colorsFor } from './colors';
import { EMPTY_SCENES, drawEmptyScene } from './emptyScenes';
import { FLOATING_THINGS, drawFloatingThing } from './floatingThings';
import { stageFor, envAt, fitBounds, fitExtent } from './engine';

const TOKENS: Record<string, string> = { '--coral': '#E8705F', '--coral-strong': '#C24F3B', '--clay-coral-light': '#F4A595', '--clay-shade': '60, 40, 20' };
const pal = paletteFrom((n) => TOKENS[n] ?? '#CCCCCC', false);

/** A context that accepts every call and records how many shapes were filled. */
function recorder(): { ctx: CanvasRenderingContext2D; fills: () => number } {
  let fills = 0;
  const gradient = { addColorStop: () => undefined };
  const state: Record<string | symbol, unknown> = {};
  const ctx = new Proxy(state, {
    get: (target, key) => {
      if (key in target) return target[key];
      if (key === 'fill') return () => (fills += 1);
      if (key === 'createLinearGradient' || key === 'createRadialGradient') return () => gradient;
      return () => undefined;
    },
    set: (target, key, value) => {
      target[key] = value;
      return true;
    },
  }) as unknown as CanvasRenderingContext2D;
  return { ctx, fills: () => fills };
}

const RealPath2D = globalThis.Path2D;
beforeAll(() => {
  // jsdom has no Path2D; the stage only builds paths and hands them to the context.
  globalThis.Path2D = class {
    moveTo() {}
    lineTo() {}
    closePath() {}
    arc() {}
  } as unknown as typeof Path2D;
});
afterAll(() => {
  globalThis.Path2D = RealPath2D;
});

describe('envAt', () => {
  it('lights the day plainly and turns the lamps on at dusk and night', () => {
    expect(envAt(13, false)).toMatchObject({ night: false, dusk: false, lamps: false, ambient: [255, 255, 255] });
    expect(envAt(19, false)).toMatchObject({ dusk: true, lamps: true });
    expect(envAt(23, false)).toMatchObject({ night: true, lamps: true });
    expect(envAt(3, false).night).toBe(true);
  });
  it('dims every hour in dark mode', () => {
    expect(envAt(13, true).ambient.every((v) => v < 200)).toBe(true);
    expect(envAt(13, true).lamps).toBe(true);
  });
});

describe('fitting', () => {
  it('keeps a scene inside its box, centred', () => {
    const LIVING_EXTENT = { x0: -0.2, y0: -0.2, x1: 4.2, y1: 3.2, zt: 2.6, zb: -0.28 };
    for (const [w, h] of [
      [560, 248],
      [358, 168],
    ]) {
      const { ox, oy, s } = fitExtent(LIVING_EXTENT, w, h, 6);
      const C30 = Math.cos(Math.PI / 6);
      const l = ox + (LIVING_EXTENT.x0 - LIVING_EXTENT.y1) * C30 * s;
      const r = ox + (LIVING_EXTENT.x1 - LIVING_EXTENT.y0) * C30 * s;
      const t = oy + ((LIVING_EXTENT.x0 + LIVING_EXTENT.y0) / 2 - LIVING_EXTENT.zt) * s;
      const b = oy + ((LIVING_EXTENT.x1 + LIVING_EXTENT.y1) / 2 - LIVING_EXTENT.zb) * s;
      expect(l).toBeGreaterThanOrEqual(5.99);
      expect(r).toBeLessThanOrEqual(w - 5.99);
      expect(t).toBeGreaterThanOrEqual(5.99);
      expect(b).toBeLessThanOrEqual(h - 5.99);
      expect(Math.abs(l + r - w)).toBeLessThan(0.01);
    }
  });
  it('fills the limiting side of measured bounds', () => {
    const fit = fitBounds({ x0: -1, y0: -2, x1: 1, y1: 0 }, 200, 100, 10);
    expect(fit.s).toBe(40);
    expect(fit.ox).toBe(100);
    expect(fit.oy).toBe(90);
  });
});

describe('drawing', () => {
  const stage = (hour: number) => {
    const r = recorder();
    return { st: stageFor(r.ctx, 100, 60, 30, pal, envAt(hour, false), colorsFor(pal), 1), fills: r.fills };
  };
  it.each(EMPTY_SCENES)('draws the %s scene', (scene) => {
    const { st, fills } = stage(13);
    drawEmptyScene(st, scene);
    expect(fills()).toBeGreaterThan(3);
  });
  it.each(FLOATING_THINGS)('draws the floating %s', (thing) => {
    const { st, fills } = stage(13);
    drawFloatingThing(st, thing);
    expect(fills()).toBeGreaterThan(0);
  });
});
