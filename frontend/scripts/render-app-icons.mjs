/**
 * @file render-app-icons.mjs
 * @description Writes the Reel mark's files in public/icons from Frameer's suite marks (icons/suiteMark.ts; the file list is icons/suiteIconFiles.ts), per docs/design/mark.md: the SVGs (home-screen tile, maskable, glass ticket without backdrop, white rail card, coral small tile, Mono for the Safari mask, and the adaptive favicon) and the PNGs the manifest, the browser tab and the home screen use (coral tile at 16 px, white card at 32 and 48, the home-screen tile from 72, maskable and dark, and the ticket without backdrop for the manifest's `any` icons, which Windows shows as they are).
 * sharp is not one of Reel's dependencies: the SVGs are always written, the PNGs only when sharp loads, either installed here or from the package.json named by SHARP_FROM (any suite app's frontend has it).
 *
 * Usage: npm run icons            (or: SHARP_FROM=../../yard/frontend/package.json npm run icons)
 * The kit is plain TypeScript with relative imports only, so Node (24+) loads it directly.
 */
import { mkdirSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { suiteIconPngs, suiteIconSvgs } from '../src/frameer/src/icons/suiteIconFiles.ts';

const OUT = join(dirname(fileURLToPath(import.meta.url)), '../public/icons');

async function loadSharp() {
  try {
    return (await import('sharp')).default;
  } catch {
    const from = process.env.SHARP_FROM;
    return from ? createRequire(resolve(from))('sharp') : null;
  }
}

const FILES = suiteIconSvgs('reel');
mkdirSync(OUT, { recursive: true });
for (const [name, svg] of Object.entries(FILES)) writeFileSync(join(OUT, name), svg);
console.log(`wrote ${Object.keys(FILES).length} SVGs`);

const sharp = await loadSharp();
if (!sharp) {
  console.log('sharp did not load, so the PNGs were left as they are; set SHARP_FROM to a package.json that has it.');
  process.exit(0);
}

const noBackdrop = [192, 512].map((size) => [`icon-no-backdrop-${size}.png`, FILES['app-icon-no-backdrop.svg'], size]);
for (const [file, svg, size] of [...suiteIconPngs('reel'), ...noBackdrop]) await sharp(Buffer.from(svg), { density: 384 }).resize(size, size).png().toFile(join(OUT, file));
console.log('wrote the PNGs');
