# The Reel mark

The mark is **a cinema ticket**: the card itself is the ticket (two notches in its sides), with a solid play mark and a tear line of four dots, and a second ticket fanned behind it. It is drawn with the other suite marks by Frameer's `icons/suiteMark.ts` (each app's card takes the shape of what it is, one moving part, sheets only where the app holds many of something), so the icon files and the mark in the UI never differ.

Source: Frameer [`icons/suiteMark.ts`](../../frontend/src/frameer/src/icons/suiteMark.ts) (`SUITE_MARKS.reel`). Rendered files: [`frontend/public/icons/`](../../frontend/public/icons/).

## Glyph (24-unit grid)

| Part | Geometry | Paint |
|---|---|---|
| Play mark | `M9.4 9 14.4 12l-5 3z`, solid with round joins, class `m1` | the drawing's paint |
| Tear line | four dots, r .8, at x 20, y 7.2, 10.4, 13.6 and 16.8 | the same paint |

The glyph sits at x 236 on the 512 card grid (left of centre, the tear line on the right). Sheets: `fan` (two, the ticket's own shape turned −10° and 9°).

## Drawings by size

| Drawing | Sizes | Built from | Paint | Stroke | Glyph scale in the 512 grid |
|---|---|---|---|---|---|
| Full | 48 px and up | the two fanned tickets, glass card, shadow | ink gradient (`ink24`) | 2.5 | 12 |
| Paper | 20–47 px, the rail, 32 and 48 px icons | the ticket flat in white with a coral edge, no sheets | coral `#D54A33` | 2.9 | 13.5 |
| Tile | 16 px, the small icon on a light tab | the ticket itself as the coral tile, no sheets | cream `#FFF7F1` | 2.9 | 13.5 |
| Favicon | `favicon.svg` | Tile on a light tab bar, Paper on a dark one (`prefers-color-scheme` inside the SVG) | as each | | |
| Backdrop / maskable | app icons | the suite's home tile (Frameer's `homeTile`) with the Full drawing | as Full | 2.5 | 12 |
| Mono | Safari mask | the ticket's outline, stroke 22, with the play mark | `#111` | 2.4 | 12 |

## Motion

The play mark is the moving part (`m1`; Frameer's `styles/suite-mark.css`, imported by `reel-mark.css`): on hover or focus the mark lifts 1.5 px and the play mark nudges right 0.9 grid units; with `data-spinning` (the sign-in art) it pulses on its own. Reduced motion stops all of it.

## Files

`npm run icons` (in `frontend/`) writes them. The SVGs are always written. The PNGs need `sharp`, which is not one of Reel's dependencies: install it, or point `SHARP_FROM` at the `package.json` of a project that has it.

- `app-icon.svg`, `app-icon-maskable.svg`: Full on the home tile; `app-icon-no-backdrop.svg`: Full; `app-icon-rail.svg`: Paper; `app-icon-small.svg`: Tile; `app-icon-outline.svg`: Mono; `favicon.svg`: the adaptive favicon;
- `icon-16.png` Tile; `icon-32.png`, `icon-48.png` Paper; `favicon.png` Tile; `icon-72` … `icon-512.png`, `icon-maskable-*.png`, `icon-dark-*.png`: the manifest and the iOS home screen;
- `icon-no-backdrop-192.png`, `icon-no-backdrop-512.png`: Full, for the manifest's `any` icons, which Windows shows as they are.
