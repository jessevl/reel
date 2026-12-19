/**
 * @file grow.test.ts
 * @description The hover card's placement: centred on its poster, 414 px wide with a 16:9 picture, and kept inside the
 * window at its edges (left, right and bottom).
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import { GROW_WIDTH, placeCard } from './grow';

const view = { width: 1440, height: 900 };
const poster = (left: number, top: number) => ({ left, top, width: 148, height: 222 });

describe('placeCard', () => {
  it('centres the card on the poster', () => {
    const p = placeCard(poster(600, 300), 120, view);
    expect(p.width).toBe(GROW_WIDTH);
    expect(p.mediaHeight).toBe(Math.round((GROW_WIDTH * 9) / 16));
    expect(p.left + p.width / 2).toBeCloseTo(674, 0);
    expect(Math.abs(p.top + p.mediaHeight / 2 - 411)).toBeLessThanOrEqual(1);
    expect(p.originX).toBe(Math.round(674 - p.left));
  });

  it('stays inside the window', () => {
    expect(placeCard(poster(2, 300), 120, view).left).toBe(10);
    const right = placeCard(poster(1380, 300), 120, view);
    expect(right.left + right.width).toBe(1430);
    const low = placeCard(poster(600, 800), 120, view);
    expect(low.top + low.mediaHeight + 120).toBe(890);
  });

  it('fits a narrow window', () => {
    expect(placeCard(poster(10, 10), 100, { width: 300, height: 800 }).width).toBe(280);
  });
});
