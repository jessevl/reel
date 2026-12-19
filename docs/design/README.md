# Design

Reel uses the suite's design language from Frameer (`frontend/src/frameer`): tokens, line icons, the rail and stage, the phone bars and the settings kit. This page says what Reel adds. The app's mark is in [mark.md](mark.md).

## Tokens Reel adds

`src/index.css` imports Tailwind, Frameer's tokens and base styles, the Geist fonts and `styles/reel.css`. Each area keeps its own stylesheet next to its components.

| Token | Light | Dark | Use |
| --- | --- | --- | --- |
| `--reel-ok`, `--reel-ok-soft` | `#2F7D4F` | `#6CC795` | Available |
| `--reel-warn`, `--reel-warn-soft` | `#8F5A0B` | `#E3AE55` | Wanted |
| `--reel-bad`, `--reel-bad-soft` | `#B23A2C` | `#F08877` | Failed, the reason a release was skipped |
| `--reel-poster-radius` | `--radius-thumb` | | Posters, stills, wide cards |

State colors are for library states only. Coral marks actions, the current item and progress. The current item is a soft coral fill with a thin ring, never a colored bar at its edge.

## Layout

- **Desktop:** Frameer's `AppFrame`. The rail stands on the canvas. One card holds the section's pane (Discover, Settings) and the stage. Each page draws the docked bar with the breadcrumb and its tools, and the content scrolls under it.
- The pane's heading is in line with the docked bar. While the pane docks, the breadcrumb starts one level below the section, so the name is not shown twice. From 768 to 1100 px the pane floats over the stage.
- **Phone:** Frameer's `PhoneHeader` with at most three icons, and the floating `PhoneTabBar`.
- **Settings** are built from Frameer's settings kit. Icons tell rows apart, never color. Choices save at once; typed text has a Save button.

## Parts

- **Shelves** scroll sideways inside themselves, never the page. They snap, fade where more waits, and show arrow buttons on hover. A shelf is one Tab stop; the arrow keys, Home and End move along it.
- **Posters** are 2:3 and wide cards 16:9. The state chip sits in the top left, and progress is a 4 px meter at the foot.
- **Chips** say one thing: "Available", "Wanted", "41%", "Coming", "Not followed".
- **Release reasons** are one sentence each: green for the chosen one, muted for accepted ones, red for skipped ones.
- **Hover card:** on a device with a mouse, a poster grows into a card after 400 ms or on keyboard focus.
- **Ratings** are pills with the service's name in text, never a logo.
- **The player** is always dark, with its controls on scrims. The info panel says how the file plays.
- **Toasts** pause under the pointer or focus, and count repeats instead of stacking.

## Trailers

A trailer never plays by itself: not on hover, not in a banner, not when a page opens. It plays in place, after a press, through `youtube-nocookie.com`. Video cards show the title's own backdrop, so nothing is loaded from Google before someone chooses to play.

## Motion and loading

- Use the motion tokens in `styles/reel.css`: `--dur-press` (90 ms), `--dur-quick` (150 ms), `--dur-gentle` (240 ms) and `--dur-slow` (360 ms), all on `--ease-out`. Everything stops with reduced motion.
- Loading shows nothing for 300 ms, then a skeleton in the shape of what is coming, and after 3 seconds a line of text.
- Back restores the scroll position of the page and of each shelf.

## Pictures

- Posters, backdrops, stills and logos come from TMDB through `/images/{size}/...`. A missing picture shows the title on a quiet tile.
- Reel's own pictures are clay, drawn on Frameer's clay kit (`components/pictures`, a lazy chunk): small things around the sign-in screen and a scene for each empty or error state. Their colors live in `pictures/colors.ts`; coral comes from the theme.

## Copy

Plain, specific, sentence case, no exclamation marks. Errors say what went wrong and where to fix it ("SABnzbd is not set up yet. Add it in Settings › Downloads."). Times are local; dates read "Wed 19 Nov", "Tomorrow", "in 3 days".
