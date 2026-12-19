/**
 * @file grow.ts
 * @description Where the hover card goes: about 414 px wide, centred on the poster it grows out of, its 16:9 picture
 * level with the poster's middle, kept inside the window with a margin; and whether this device should grow cards at
 * all (a fine pointer that can hover: no touch screens).
 * Adapted from HolyArrs (AGPL-3.0), app/frontend/src/lib/ui/grow.ts
 * Used by: useHoverCard.
 */

export const GROW_WIDTH = 414;
export const GROW_DELAY = 400;

export interface Rect {
  left: number;
  top: number;
  width: number;
  height: number;
}

export interface Placement {
  left: number;
  top: number;
  width: number;
  mediaHeight: number;
  /** Where the card's growth starts, relative to the card (the poster's centre), for transform-origin. */
  originX: number;
  originY: number;
}

/** Places a card of `panelHeight` under its picture over the poster at `art`, inside a `view` of the given size. */
export function placeCard(art: Rect, panelHeight: number, view: { width: number; height: number }, margin = 10): Placement {
  const width = Math.round(Math.max(art.width, Math.min(GROW_WIDTH, view.width - margin * 2)));
  const mediaHeight = Math.round((width * 9) / 16);
  const total = mediaHeight + panelHeight;
  let left = art.left + art.width / 2 - width / 2;
  left = Math.min(Math.max(left, margin), view.width - margin - width);
  let top = art.top + art.height / 2 - mediaHeight / 2;
  if (top + total > view.height - margin) top = view.height - margin - total;
  top = Math.max(top, margin);
  return {
    left: Math.round(left),
    top: Math.round(top),
    width,
    mediaHeight,
    originX: Math.round(art.left + art.width / 2 - left),
    originY: Math.round(art.top + art.height / 2 - top),
  };
}

/** True on a device with a mouse or trackpad (hover and a fine pointer). */
export function canGrow(): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia('(hover: hover) and (pointer: fine)').matches;
}
