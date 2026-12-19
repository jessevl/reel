/**
 * @file colors.ts
 * @description The clay materials of Reel's pictures, in one place: warm room colours
 * (linen, oak, sage, blush, mustard), with coral taken from the theme's clay palette so the accent follows the tokens.
 * The pictures follow light and dark through the light pass (engine.ts), not through a second set of colours.
 * Used by: engine.ts, things.ts, emptyScenes.ts, floatingThings.ts.
 */
import { colorsFor as houseColors, type Colors as HouseColors } from '@frameer/clay/house/colors';
import type { ClayPalette } from '@frameer/clay';
import { mix } from '@frameer/icons/palette';

const BASE = {
  wall: '#F6F1EA',
  wallWarm: '#F3E6DA',
  cut: '#FFFDFA',
  plinth: '#D6CDC1',
  wood: '#E6CFAE',
  woodDeep: '#CFAE86',
  oak: '#DCC096',
  walnut: '#A67C59',
  stone: '#F2EFEA',
  linen: '#E6DCCD',
  linenDeep: '#D2C5B3',
  cream: '#FBF6EE',
  white: '#FFFFFF',
  grey: '#CFCAC3',
  greyDeep: '#A8A29A',
  coral: '#E8705F',
  coralLight: '#F4A595',
  coralDeep: '#C24F3B',
  blush: '#F5D3C8',
  terracotta: '#D88D70',
  rust: '#C46F50',
  sage: '#A9B89B',
  sageDeep: '#7F9373',
  sageLight: '#CDD8C2',
  leaf: '#86A277',
  leaf2: '#A9C095',
  leafDark: '#6C8A63',
  blue: '#9DB4C4',
  blueDeep: '#6F8DA4',
  glass: '#DDEBF1',
  navy: '#3E4E68',
  mustard: '#E6C06E',
  ochre: '#D4A657',
  lilac: '#C9C0DA',
  ink: '#3B3633',
  graphite: '#5B5551',
  steel: '#CBC9C5',
  chrome: '#E3E2DF',
  screen: '#2B2D33',
  ginger: '#E2A66B',
  gingerDeep: '#C98A50',
  popcorn: '#FFF4DC',
  butter: '#F6D98E',
};

/** Frameer's materials (the house engine draws with them) with Reel's own on top. */
export type Colors = HouseColors & typeof BASE;

/** The materials for a palette: coral from the theme (when it is a plain hex), the rest fixed. */
export function colorsFor(pal: ClayPalette): Colors {
  const hex = (v: string, fallback: string) => (/^#[0-9a-f]{6}$/i.test(v) ? v : fallback);
  const coral = hex(pal.coral, BASE.coral);
  return { ...houseColors(pal), ...BASE, coral, coralLight: hex(pal.coralLight, mix(coral, '#FFFFFF', 0.35)), coralDeep: hex(pal.coralDeep, BASE.coralDeep) };
}

/** Lighter or darker by t (0 to 1). */
export const lt = (c: string, t: number): string => mix(c, '#FFFFFF', t);
export const dk = (c: string, t: number): string => mix(c, '#000000', t);

export type RGB = readonly [number, number, number];

/** Lamp light, and the cool light of a screen. */
export const WARM: RGB = [255, 196, 140];
export const SCREEN: RGB = [150, 170, 255];

export function rgbOf(hex: string): RGB {
  const n = parseInt(hex.slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

export const rgba = (hex: string, a: number): string => `rgba(${rgbOf(hex).join(',')},${a})`;

/** Fixed light colours: skies by the hour, lamp and moon glow, the TV's screen and the film frame on it. */
export const LIGHT = {
  white: '#FFFFFF',
  shadeGlow: '#FFE2C2',
  bulb: '#FFD9A0',
  nightTop: '#1E2A44',
  nightLow: '#34436A',
  dawnTop: '#9DB4D8',
  dawnLow: '#F2CDB2',
  duskTop: '#5B6C97',
  duskLow: '#E9B49A',
  dayTop: '#BFDDEE',
  dayLow: '#E7F2F6',
  moonHalo: '#B8BCC8',
  moon: '#FFF7E3',
  duskCloud: '#E8E0DA',
  sun: '#FFD7A8',
  duskHill: '#8E8FA8',
  dayHill: '#B9CCA3',
  screenEdge: '#5A5C63',
  screenSheen: '#D8D8DE',
  screenOff: '#232634',
  screenDim: '#B9B6C8',
  filmSky: '#3A3F78',
  filmSun: '#F2B48C',
  filmMid: '#B8627C',
  filmGlow: '#FFE6C4',
};
