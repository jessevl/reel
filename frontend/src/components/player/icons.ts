/**
 * @file icons.ts
 * @description The player's own line icons, drawn with the Frameer line kit so they sit next to its play, pause,
 * sound, picture-in-picture and fullscreen drawings: Chromecast, AirPlay, Play on TV, subtitles, and back/forward 10 seconds.
 * Rules: registered once when this module loads (before the first render); names are the player's own (registering
 * a name Frameer already draws throws), and they are declared on ExtraLineNames so LineIcon stays typed.
 * Used by: the player's controls, top bar and unplayable screen (import this module for its side effect).
 */
import { registerLineIcons, type LineDef } from '@frameer/icons';

declare module '@frameer/icons/line' {
  interface ExtraLineNames {
    castscreen: true;
    airplay: true;
    tvplay: true;
    captions: true;
    replay10: true;
    forward10: true;
  }
}

/** A rounded rectangle as a closed path (x, y, width, height, radius). */
const box = (x: number, y: number, w: number, h: number, r: number) =>
  `M${x + r},${y}h${w - 2 * r}a${r},${r} 0 0 1 ${r},${r}v${h - 2 * r}a${r},${r} 0 0 1 ${-r},${r}h${-(w - 2 * r)}a${r},${r} 0 0 1 ${-r},${-r}v${-(h - 2 * r)}a${r},${r} 0 0 1 ${r},${-r}Z`;

const PLAYER_ICONS = {
  castscreen: {
    name: 'Cast',
    draw: (h) =>
      h.i('M3 8.2V6.5A2.5 2.5 0 0 1 5.5 4h13A2.5 2.5 0 0 1 21 6.5v11a2.5 2.5 0 0 1-2.5 2.5h-5') +
      h.i('M3 11.6a8.4 8.4 0 0 1 8.4 8.4', h.sw, 'tw2') +
      h.i('M3 15.2a4.8 4.8 0 0 1 4.8 4.8', h.sw, 'tw1') +
      `<circle cx="3.9" cy="19.1" r="1.25" fill="currentColor"/>`,
  },
  airplay: {
    name: 'AirPlay',
    draw: (h) =>
      h.i('M7.2 17H5.5A2.5 2.5 0 0 1 3 14.5v-8A2.5 2.5 0 0 1 5.5 4h13A2.5 2.5 0 0 1 21 6.5v8a2.5 2.5 0 0 1-2.5 2.5h-1.7') +
      h.g('M12 13.6l4.6 6.2H7.4Z', 'go'),
  },
  tvplay: {
    name: 'Play on TV',
    draw: (h) => h.g(box(2.5, 4, 19, 13, 2.5)) + h.i('M8 20.5h8') + h.g('M10.4 7.9l4.4 2.6l-4.4 2.6Z', 'go'),
  },
  captions: {
    name: 'Subtitles',
    draw: (h) => h.g(box(2.5, 5, 19, 14, 3)) + h.i('M6.5 11.4h3.2M12 11.4h5.5M6.5 14.8h7M15.8 14.8h1.7'),
  },
  replay10: {
    name: 'Back 10 seconds',
    draw: (h) => h.i('M5.4 13.2a7 7 0 1 0 2.2-6.1', h.sw, 'ccw') + h.i('M6.9 3.4v4h4') + h.i('M10.6 11.2l1.2-.8v5'),
  },
  forward10: {
    name: 'Forward 10 seconds',
    draw: (h) => h.i('M18.6 13.2a7 7 0 1 1-2.2-6.1', h.sw, 'cw') + h.i('M17.1 3.4v4h-4') + h.i('M10.6 11.2l1.2-.8v5'),
  },
} satisfies Record<string, LineDef>;

registerLineIcons(PLAYER_ICONS);
