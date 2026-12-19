/**
 * @file emptyScenes.ts
 * @description The small clay scenes of Reel's empty and error states, each one object or two on a soft slab: the
 * sofa with the cat asleep (nothing for tonight), a shelf of film cases and a reel (an empty library), a magnifier on a
 * popcorn bucket (search), the magnifier over an empty bowl (nothing found), a stack of cases with a coral bookmark
 * (the watchlist), a desk calendar, a satellite dish and a parcel (downloads), an hourglass (history), a shield (the
 * blocklist), a television with static and its plug out (an error), a padlocked cabinet (admin only), a telescope
 * (Discover) and an open box of cases (a list). Drawn in the day's light, dimmed in dark mode; cached per size.
 * Used by: Pictures.tsx (EmptyCanvas).
 */
import type { ClayPalette, Point3 } from '@frameer/clay';
import { mix } from '@frameer/icons/palette';
import { colorsFor, dk, lt, LIGHT } from './colors';
import { TAU, envAt, fitBounds, fitExtent, hsh, measure, render, rr, type Bounds2, type Extent, type Pt2, type Stage } from './engine';
import { bowl, cat, filmCase, floorLamp, mug, plant, popcorn, pouf, quadX, quadY, reel, rug, sofaN, tvY } from './things';

export const EMPTY_SCENES = ['tonight', 'library', 'search', 'nothing-found', 'watchlist', 'calendar', 'downloads', 'history', 'blocklist', 'error', 'locked', 'discover', 'list'] as const;

export type EmptyScene = (typeof EMPTY_SCENES)[number];

interface SceneDef {
  /** The slab's size in plan. */
  w: number;
  d: number;
  /** The highest point above the slab. */
  zt: number;
  draw: (st: Stage) => void;
}

/** Points on a circle standing in the plane y = at, centred at (xc, zc). */
const circleY = (xc: number, zc: number, r: number, at: number, n = 26): Point3[] => Array.from({ length: n }, (_, i) => [xc + r * Math.cos((i / n) * TAU), at, zc + r * Math.sin((i / n) * TAU)] as const);

/** Book or case spines on the face y = at, between x0 and x1. */
function spines(st: Stage, x0: number, x1: number, z0: number, z1: number, at: number, seed: number): void {
  const C = st.col;
  const cols = [C.coral, C.blue, C.mustard, C.sage, C.cream, C.blueDeep, C.terracotta, C.navy];
  let a = x0 + 0.02;
  let i = 0;
  while (a < x1 - 0.05) {
    const w = 0.04 + hsh(seed + i) * 0.03;
    const h = (z1 - z0) * (0.7 + hsh(seed + i * 3.3) * 0.26);
    if (hsh(seed + i * 7.7) > 0.88) {
      a += 0.08;
      i++;
      continue;
    }
    const col = cols[Math.floor(hsh(seed + i * 1.7) * cols.length)];
    st.fill(quadY(a, Math.min(a + w, x1 - 0.02), z0, z0 + h, at), col);
    st.line([a + w * 0.2, at + 0.001, z0 + h * 0.78], [a + w * 0.8, at + 0.001, z0 + h * 0.78], lt(col, 0.5), st.lw(0.8));
    a += w + 0.008;
    i++;
  }
}

/** A magnifier: a round lens in a thick rim standing in the plane y = at, its handle running down to (hx, hy, hz). */
function magnifier(st: Stage, xc: number, zc: number, at: number, r: number, handle: Point3): void {
  const C = st.col;
  const c = st.c;
  const [hx0, hy0] = st.P(xc, at, zc);
  const [hx1, hy1] = st.P(handle[0], handle[1], handle[2]);
  const ang = Math.atan2(hy1 - hy0, hx1 - hx0);
  const R = r * st.s;
  // Handle first, from the rim outward: a walnut shaft with a coral grip.
  const sx = hx0 + Math.cos(ang) * R * 1.05;
  const sy = hy0 + Math.sin(ang) * R * 1.05;
  c.lineCap = 'round';
  c.beginPath();
  c.moveTo(sx, sy);
  c.lineTo(hx1, hy1);
  c.strokeStyle = C.graphite;
  c.lineWidth = Math.max(3, R * 0.32);
  c.stroke();
  const gx = sx + (hx1 - sx) * 0.38;
  const gy = sy + (hy1 - sy) * 0.38;
  c.beginPath();
  c.moveTo(gx, gy);
  c.lineTo(hx1, hy1);
  c.strokeStyle = C.coral;
  c.lineWidth = Math.max(4, R * 0.42);
  c.stroke();
  c.beginPath();
  c.moveTo(gx + (hx1 - gx) * 0.1, gy + (hy1 - gy) * 0.1 - R * 0.06);
  c.lineTo(hx1 - (hx1 - gx) * 0.12, hy1 - (hy1 - gy) * 0.12 - R * 0.06);
  c.strokeStyle = lt(C.coral, 0.35);
  c.lineWidth = Math.max(1, R * 0.1);
  c.stroke();
  // The rim (a little depth behind), the glass and its gleam.
  st.fill(circleY(xc + 0.012, zc - 0.01, r * 1.12, at - 0.02), dk(C.graphite, 0.15));
  st.fill(circleY(xc, zc, r * 1.12, at), C.graphite);
  const glass = st.fill(circleY(xc, zc, r * 0.92, at + 0.002), mix(C.glass, LIGHT.white, 0.2));
  c.save();
  c.clip(glass);
  c.globalAlpha = 0.85;
  const g = c.createLinearGradient(hx0 - R, hy0 - R, hx0 + R, hy0 + R);
  g.addColorStop(0, 'rgba(255,255,255,.9)');
  g.addColorStop(0.5, 'rgba(200,226,236,.35)');
  g.addColorStop(1, 'rgba(160,196,214,.6)');
  c.fillStyle = g;
  c.fill(glass);
  c.beginPath();
  c.ellipse(hx0 - R * 0.3, hy0 - R * 0.32, R * 0.32, R * 0.12, -0.7, 0, TAU);
  c.fillStyle = 'rgba(255,255,255,.95)';
  c.fill();
  c.restore();
  c.beginPath();
  c.arc(hx0, hy0, R * 1.02, Math.PI * 1.05, Math.PI * 1.45);
  c.strokeStyle = lt(C.graphite, 0.45);
  c.lineWidth = Math.max(1, R * 0.08);
  c.stroke();
}

/** A few sparkles, drawn crisp after the light pass. */
function sparkles(st: Stage, pts: [number, number, number, number][], col: string): void {
  const marks = pts.map(([x, y, z, k]) => [...st.P(x, y, z), k * st.s] as const);
  st.post.push((o) => {
    o.save();
    o.fillStyle = col;
    for (const [a, b, r] of marks) {
      o.beginPath();
      o.moveTo(a, b - r);
      o.quadraticCurveTo(a, b, a + r, b);
      o.quadraticCurveTo(a, b, a, b + r);
      o.quadraticCurveTo(a, b, a - r, b);
      o.quadraticCurveTo(a, b, a, b - r);
      o.fill();
    }
    o.restore();
  });
}

const SCENES: Record<EmptyScene, SceneDef> = {
  tonight: {
    w: 2.5,
    d: 1.6,
    zt: 1.3,
    draw: (st) => {
      const C = st.col;
      rug(st, 0.3, 0.75, 1.7, 0.75, { col: C.blush, r: 0.18 });
      sofaN(st, 0.3, 0.12, 1.66, 0.84, { pillows: [[0.05, C.coral], [0.95, C.mustard]], on: (z, x0) => cat(st, x0 + 0.5, 0.62, z, 1.25, { zzz: true }) });
      floorLamp(st, 2.18, 0.32, st.env.lamps);
      pouf(st, 1.3, 1.25, 0.22, C.sage);
      st.add(1.3, 1.25, () => popcorn(st, 1.3, 1.25, 0.26, 1.1), 0.2);
      plant(st, 0.16, 1.2, 'snake', { k: 0.9 });
    },
  },
  library: {
    w: 2.3,
    d: 1.3,
    zt: 1.1,
    draw: (st) => {
      const C = st.col;
      st.add(0.9, 0.4, () => {
        const x = 0.2;
        const y = 0.15;
        const w = 1.4;
        const d = 0.42;
        const h = 0.78;
        st.shadowR(x, y, w, d, { h: 0.7, a: 0.18, r: 0.02 });
        st.box(x, y, 0, w, d, h, C.cream);
        const yy = y + d + 0.003;
        for (let i = 0; i < 2; i++) {
          const z0 = 0.05 + ((h - 0.08) * i) / 2;
          const z1 = 0.05 + ((h - 0.08) * (i + 1)) / 2 - 0.04;
          st.fill(quadY(x + 0.04, x + w - 0.04, z0, z1, yy), dk(C.cream, 0.18));
          spines(st, x + 0.05, i ? x + w - 0.42 : x + w - 0.05, z0, z1, yy + 0.001, i * 17 + 4);
        }
        plant(st, x + w - 0.2, y + 0.2, 'trail', { z: h, now: true, k: 1.1 });
        filmCase(st, x + 0.15, y + 0.08, h, C.coral, { lying: true });
        filmCase(st, x + 0.17, y + 0.1, h + 0.05, C.mustard, { lying: true });
      });
      st.add(1.95, 0.9, () => {
        st.shadowC(1.95, 0.95, 0.24, { h: 0.4, a: 0.16 });
        reel(st, 1.95, 0.85, 0, 0.28);
      });
      plant(st, 0.25, 1.0, 'herb', { k: 1.4 });
    },
  },
  search: {
    w: 1.4,
    d: 1.15,
    zt: 1.0,
    draw: (st) => {
      st.add(0.5, 0.45, () => {
        st.shadowC(0.5, 0.45, 0.36, { h: 0.6 });
        popcorn(st, 0.5, 0.45, 0, 3.4);
      });
      st.add(1.1, 0.8, () => magnifier(st, 1.02, 0.4, 0.82, 0.24, [1.12, 1.05, 0.02]), 0.6);
      st.add(0.3, 0.95, () => {
        for (const [dx, dy] of [
          [0, 0],
          [0.12, 0.05],
          [-0.05, 0.12],
        ])
          st.sph(0.3 + dx, 0.95 + dy, 0.04, 0.04, st.col.popcorn);
      });
    },
  },
  'nothing-found': {
    w: 1.4,
    d: 1.15,
    zt: 1.0,
    draw: (st) => {
      st.add(0.55, 0.5, () => {
        st.shadowC(0.55, 0.5, 0.4, { h: 0.3 });
        bowl(st, 0.55, 0.5, 0, 3.0, st.col.blue);
      });
      st.add(1.1, 0.85, () => magnifier(st, 0.95, 0.52, 0.85, 0.22, [1.2, 1.05, 0.02]), 0.6);
      st.add(0.25, 1.0, () => st.sph(0.25, 1.0, 0.04, 0.04, st.col.popcorn));
    },
  },
  watchlist: {
    w: 1.5,
    d: 1.25,
    zt: 0.8,
    draw: (st) => {
      const C = st.col;
      st.add(0.6, 0.5, () => {
        st.shadowR(0.3, 0.3, 0.84, 0.62, { h: 0.4, a: 0.2 });
        const cols = [C.navy, C.sage, C.mustard, C.blueDeep, C.cream];
        cols.forEach((col, i) => {
          const dx = (hsh(i * 2.1) - 0.5) * 0.08;
          const dy = (hsh(i * 4.3) - 0.5) * 0.08;
          st.rbox(0.3 + dx, 0.3 + dy, i * 0.1, 0.84, 0.62, 0.1, 0.03, col);
          st.fill(quadX(0.36 + dy, 0.86 + dy, i * 0.1 + 0.025, i * 0.1 + 0.075, 1.141 + dx), lt(col, 0.55), false);
          if (i === 2) {
            // The bookmark: a coral ribbon out from between the cases, down the front.
            const at = 1.142 + dx;
            st.fill(
              [
                [at, 0.68, i * 0.1 + 0.07],
                [at, 0.8, i * 0.1 + 0.07],
                [at, 0.8, -0.1],
                [at, 0.74, -0.04],
                [at, 0.68, -0.1],
              ],
              C.coral,
            );
            st.line([at + 0.001, 0.7, i * 0.1 + 0.05], [at + 0.001, 0.7, -0.06], lt(C.coral, 0.3), st.lw(0.8));
          }
        });
      });
      mug(st, 0.25, 1.0, 0, C.coralLight, true);
    },
  },
  calendar: {
    w: 1.5,
    d: 1.15,
    zt: 1.0,
    draw: (st) => {
      const C = st.col;
      st.add(0.65, 0.45, () => {
        const x = 0.3;
        const y = 0.3;
        st.shadowR(x, y, 0.8, 0.36, { h: 0.6, a: 0.2 });
        st.rbox(x, y, 0, 0.8, 0.36, 0.08, 0.03, C.walnut);
        st.box(x + 0.04, y + 0.06, 0.08, 0.72, 0.24, 0.66, C.cream);
        const at = y + 0.3 + 0.002;
        st.fill(quadY(x + 0.06, x + 0.74, 0.58, 0.72, at), C.coral);
        for (const rx of [0.22, 0.6]) st.cyl(x + rx, y + 0.18, 0.74, 0.025, 0.06, C.graphite);
        for (let r = 0; r < 3; r++)
          for (let k = 0; k < 4; k++) {
            const a = x + 0.12 + k * 0.15;
            const z = 0.42 - r * 0.13;
            const pick = r === 1 && k === 2;
            st.fill(quadY(a, a + 0.11, z, z + 0.09, at), pick ? lt(C.coral, 0.7) : dk(C.cream, 0.13), false);
            if (pick) st.fill(circleY(a + 0.055, z + 0.045, 0.04, at + 0.001, 14), C.coral, false);
          }
      });
      plant(st, 1.2, 0.85, 'herb', { k: 1.3 });
    },
  },
  downloads: {
    w: 1.7,
    d: 1.3,
    zt: 1.1,
    draw: (st) => {
      const C = st.col;
      const c = st.c;
      st.add(0.55, 0.5, () => {
        st.shadowC(0.55, 0.5, 0.3, { h: 0.6 });
        st.cyl(0.55, 0.5, 0, 0.16, 0.05, C.graphite);
        st.cyl(0.55, 0.5, 0.05, 0.03, 0.42, C.steel);
        // The dish: an open bowl tipped toward the sky at the top right.
        const [cx, cy] = st.P(0.55, 0.5, 0.62);
        const R = 0.42 * st.s;
        c.save();
        c.translate(cx, cy);
        c.rotate(-0.55);
        const g = c.createLinearGradient(-R, 0, R, 0);
        g.addColorStop(0, C.white);
        g.addColorStop(1, C.grey);
        c.beginPath();
        c.ellipse(0, 0, R, R * 0.42, 0, 0, Math.PI);
        c.fillStyle = dk(C.grey, 0.08);
        c.fill();
        c.beginPath();
        c.ellipse(0, 0, R, R * 0.42, 0, 0, TAU);
        c.fillStyle = g;
        c.fill();
        c.beginPath();
        c.ellipse(0, 0, R * 0.8, R * 0.32, 0, 0, TAU);
        c.strokeStyle = 'rgba(0,0,0,.06)';
        c.lineWidth = Math.max(1, R * 0.04);
        c.stroke();
        c.beginPath();
        c.moveTo(0, 0);
        c.lineTo(R * 0.15, -R * 0.75);
        c.strokeStyle = C.graphite;
        c.lineWidth = Math.max(1.2, R * 0.06);
        c.lineCap = 'round';
        c.stroke();
        c.beginPath();
        c.arc(R * 0.15, -R * 0.75, Math.max(2, R * 0.09), 0, TAU);
        c.fillStyle = C.coral;
        c.fill();
        c.restore();
        // Signal arcs, quiet.
        st.post.push((o) => {
          o.save();
          o.translate(cx, cy);
          o.rotate(-0.55);
          o.strokeStyle = C.coralLight;
          o.lineCap = 'round';
          for (let i = 0; i < 2; i++) {
            o.beginPath();
            o.arc(R * 0.15, -R * 0.75, R * (0.22 + i * 0.16), -Math.PI * 0.85, -Math.PI * 0.15);
            o.lineWidth = Math.max(1, R * 0.06);
            o.globalAlpha = 0.9 - i * 0.35;
            o.stroke();
          }
          o.restore();
        });
      });
      st.add(1.15, 0.85, () => {
        st.shadowR(0.9, 0.65, 0.55, 0.45, { h: 0.4, a: 0.18 });
        st.rbox(0.9, 0.65, 0, 0.55, 0.45, 0.32, 0.03, C.oak);
        st.fill(quadX(0.65, 1.1, 0.32, 0.322, 1.451), C.oak);
        st.fill([[1.1, 0.65, 0.321], [1.25, 0.65, 0.321], [1.25, 1.1, 0.321], [1.1, 1.1, 0.321]], lt(C.coralLight, 0.2), false);
        st.fill(quadX(0.82, 0.92, 0.04, 0.32, 1.452), lt(C.coralLight, 0.2), false);
        st.fill(quadY(0.98, 1.2, 0.12, 0.22, 1.101), C.cream, false);
      });
    },
  },
  history: {
    w: 1.4,
    d: 1.2,
    zt: 1.1,
    draw: (st) => {
      const C = st.col;
      st.add(0.6, 0.55, () => {
        const x = 0.6;
        const y = 0.55;
        st.shadowC(x, y, 0.3, { h: 0.8, a: 0.2 });
        st.cyl(x, y, 0, 0.3, 0.06, C.walnut);
        for (const a of [0.6, 2.7, 4.8]) st.cyl(x + Math.cos(a) * 0.24, y + Math.sin(a) * 0.24, 0.06, 0.022, 0.72, C.walnut);
        // Lower bulb with its heap of sand, then the upper bulb running out.
        st.cone(x, y, 0.06, 0.2, 0.04, 0.34, mix(C.glass, LIGHT.white, 0.3));
        st.cone(x, y, 0.06, 0.17, 0.05, 0.14, C.coralLight);
        st.cone(x, y, 0.4, 0.04, 0.2, 0.34, mix(C.glass, LIGHT.white, 0.4), { topFill: lt(C.glass, 0.5) });
        st.cone(x, y, 0.42, 0.03, 0.09, 0.08, C.coralLight);
        st.line([x, y, 0.2], [x, y, 0.42], C.coralLight, st.lw(1));
        for (const a of [0.6, 2.7, 4.8]) if (Math.sin(a) > 0) st.cyl(x + Math.cos(a) * 0.24, y + Math.sin(a) * 0.24, 0.06, 0.022, 0.72, C.walnut);
        st.cyl(x, y, 0.74, 0.3, 0.06, C.walnut);
      });
      st.add(1.05, 0.95, () => {
        filmCase(st, 0.85, 0.8, 0, C.navy, { lying: true });
        filmCase(st, 0.87, 0.82, 0.05, C.sage, { lying: true });
      });
    },
  },
  blocklist: {
    w: 1.3,
    d: 1.1,
    zt: 1.0,
    draw: (st) => {
      const C = st.col;
      st.add(0.6, 0.5, () => {
        const xc = 0.62;
        const at = 0.5;
        st.shadowR(0.25, 0.35, 0.75, 0.3, { h: 0.7, a: 0.2 });
        st.rbox(0.32, 0.35, 0, 0.6, 0.3, 0.08, 0.06, C.walnut);
        const shield = (dy: number, dz: number): Point3[] => {
          const pts: Point3[] = [];
          const w = 0.34;
          const top = 0.86;
          pts.push([xc - w, at + dy, top + dz], [xc - w * 0.4, at + dy, top + 0.05 + dz], [xc, at + dy, top + 0.08 + dz], [xc + w * 0.4, at + dy, top + 0.05 + dz], [xc + w, at + dy, top + dz]);
          for (let i = 0; i <= 10; i++) {
            const t = i / 10;
            const a = Math.PI * t;
            pts.push([xc + w * Math.cos(a), at + dy, 0.5 - Math.sin(a) * 0.4 + dz + (1 - Math.sin(a)) * 0.0]);
          }
          return pts;
        };
        st.fill(shield(-0.06, 0.0), dk(C.sageDeep, 0.2));
        const front = st.fill(shield(0, 0), C.sageDeep);
        st.c.save();
        st.c.clip(front);
        st.fill(quadY(xc - 0.07, xc + 0.07, 0.0, 1.0, at + 0.001), C.cream, false);
        st.fill(quadY(xc - 0.4, xc + 0.4, 0.58, 0.68, at + 0.001), C.cream, false);
        st.fill(quadY(xc - 0.4, xc - 0.05, 0.68, 1, at + 0.001), lt(C.sageDeep, 0.15), false);
        st.c.restore();
      });
      plant(st, 1.05, 0.85, 'herb', { k: 1.2 });
    },
  },
  error: {
    w: 1.8,
    d: 1.35,
    zt: 1.05,
    draw: (st) => {
      const C = st.col;
      st.add(0.75, 0.4, () => {
        st.shadowR(0.2, 0.2, 1.1, 0.42, { h: 0.5, a: 0.2 });
        st.rbox(0.2, 0.2, 0, 1.1, 0.42, 0.3, 0.03, C.sage);
        st.line([0.3, 0.623, 0.24], [1.2, 0.623, 0.24], dk(C.sage, 0.15), st.lw(1));
        st.box(0.6, 0.32, 0.3, 0.3, 0.12, 0.05, C.graphite, { flat: true });
        tvY(st, 0.3, 1.2, 0.35, 0.92, 'static', 0.34);
      });
      // The cable from the back, across the slab, to the plug lying loose.
      st.add(1.2, 0.95, () => {
        st.pline(
          [
            [1.3, 0.3, 0.05],
            [1.45, 0.4, 0.0],
            [1.5, 0.7, 0.0],
            [1.3, 0.95, 0.0],
            [1.1, 1.05, 0.0],
          ],
          C.ink,
          Math.max(1.4, st.s / 22),
        );
        st.rbox(0.9, 1.0, 0, 0.2, 0.12, 0.09, 0.03, C.white);
        st.line([0.92, 1.04, 0.045], [0.84, 1.04, 0.045], C.steel, Math.max(1.4, st.s / 30));
        st.line([0.92, 1.09, 0.045], [0.84, 1.09, 0.045], C.steel, Math.max(1.4, st.s / 30));
      });
    },
  },
  locked: {
    w: 1.4,
    d: 1.15,
    zt: 1.05,
    draw: (st) => {
      const C = st.col;
      const c = st.c;
      st.add(0.65, 0.45, () => {
        const x = 0.25;
        const y = 0.25;
        st.shadowR(x, y, 0.85, 0.45, { h: 0.8, a: 0.2 });
        for (const a of [0.08, 0.75]) st.box(x + a, y + 0.35, 0, 0.03, 0.03, 0.08, C.walnut, { flat: true });
        st.rbox(x, y, 0.08, 0.85, 0.45, 0.72, 0.03, C.blue);
        const yy = y + 0.452;
        st.line([x + 0.425, yy, 0.12], [x + 0.425, yy, 0.76], dk(C.blue, 0.18), st.lw(1));
        for (const k of [0.34, 0.51]) st.line([x + k, yy, 0.5], [x + k, yy, 0.62], C.ochre, st.lw(1.6));
        // The padlock through the handles.
        const [px, py] = st.P(x + 0.425, yy + 0.01, 0.42);
        const R = 0.1 * st.s;
        c.beginPath();
        c.arc(px, py - R * 0.55, R * 0.62, Math.PI, 0);
        c.strokeStyle = C.graphite;
        c.lineWidth = Math.max(1.6, R * 0.24);
        c.stroke();
        const g = c.createLinearGradient(px - R, py, px + R, py + R);
        g.addColorStop(0, lt(C.coral, 0.15));
        g.addColorStop(1, dk(C.coral, 0.12));
        c.beginPath();
        c.roundRect(px - R, py - R * 0.55, R * 2, R * 1.6, R * 0.35);
        c.fillStyle = g;
        c.fill();
        c.beginPath();
        c.arc(px, py + R * 0.1, R * 0.2, 0, TAU);
        c.fillStyle = dk(C.coral, 0.4);
        c.fill();
        c.fillRect(px - R * 0.06, py + R * 0.1, R * 0.12, R * 0.4);
        plant(st, x + 0.7, y + 0.22, 'trail', { z: 0.8, now: true, k: 1.0 });
      });
    },
  },
  discover: {
    w: 1.5,
    d: 1.2,
    zt: 1.15,
    draw: (st) => {
      const C = st.col;
      const c = st.c;
      st.add(0.65, 0.6, () => {
        const x = 0.65;
        const y = 0.6;
        st.shadowC(x, y, 0.32, { h: 0.9, a: 0.18 });
        for (const a of [0.9, 3.0, 5.0]) st.line([x + Math.cos(a) * 0.32, y + Math.sin(a) * 0.32, 0], [x, y, 0.62], C.walnut, Math.max(1.6, st.s / 20));
        st.sph(x, y, 0.62, 0.05, C.graphite);
        // The tube, pointing up to the top right, wider at the far end.
        const [ax, ay] = st.P(x - 0.32, y + 0.12, 0.5);
        const [bx, by] = st.P(x + 0.3, y - 0.22, 0.94);
        const ang = Math.atan2(by - ay, bx - ax);
        const len = Math.hypot(bx - ax, by - ay);
        c.save();
        c.translate(ax, ay);
        c.rotate(ang);
        const r0 = 0.06 * st.s;
        const r1 = 0.1 * st.s;
        const g = c.createLinearGradient(0, -r1, 0, r1);
        g.addColorStop(0, lt(C.navy, 0.35));
        g.addColorStop(0.5, C.navy);
        g.addColorStop(1, dk(C.navy, 0.25));
        c.beginPath();
        c.moveTo(0, -r0);
        c.lineTo(len, -r1);
        c.lineTo(len, r1);
        c.lineTo(0, r0);
        c.closePath();
        c.fillStyle = g;
        c.fill();
        c.fillStyle = C.mustard;
        c.fillRect(len * 0.32, -r0 * 1.12 - (r1 - r0) * 0.32, len * 0.06, (r0 + (r1 - r0) * 0.35) * 2.2);
        c.beginPath();
        c.ellipse(len, 0, r1 * 0.38, r1, 0, 0, TAU);
        c.fillStyle = C.mustard;
        c.fill();
        c.beginPath();
        c.ellipse(len + 0.5, 0, r1 * 0.28, r1 * 0.78, 0, 0, TAU);
        c.fillStyle = mix(C.glass, LIGHT.white, 0.3);
        c.fill();
        c.beginPath();
        c.ellipse(0, 0, r0 * 0.38, r0, 0, 0, TAU);
        c.fillStyle = C.graphite;
        c.fill();
        c.restore();
      });
      sparkles(
        st,
        [
          [0.9, -0.2, 1.25, 0.07],
          [1.25, 0.05, 1.05, 0.045],
          [0.55, -0.35, 1.1, 0.04],
        ],
        st.col.coral,
      );
      plant(st, 1.2, 0.95, 'herb', { k: 1.1 });
    },
  },
  list: {
    w: 1.6,
    d: 1.3,
    zt: 0.95,
    draw: (st) => {
      const C = st.col;
      st.add(0.75, 0.6, () => {
        const x = 0.3;
        const y = 0.3;
        const w = 0.9;
        const d = 0.62;
        const h = 0.4;
        const kraft = C.oak;
        st.shadowR(x, y, w, d, { h: 0.5, a: 0.2 });
        st.box(x, y, 0, w, d, 0.02, kraft, { flat: true });
        st.box(x, y, 0.02, w, 0.03, h, dk(kraft, 0.1), { flat: true });
        st.box(x, y, 0.02, 0.03, d, h, dk(kraft, 0.06), { flat: true });
        // Back flaps leaning out.
        st.fill([[x, y, h + 0.02], [x + w, y, h + 0.02], [x + w, y - 0.18, h + 0.26], [x, y - 0.18, h + 0.26]], lt(kraft, 0.1));
        st.fill([[x, y, h + 0.02], [x, y + d, h + 0.02], [x - 0.18, y + d, h + 0.26], [x - 0.18, y, h + 0.26]], kraft);
        const cols = [C.coral, C.navy, C.mustard, C.sage, C.blueDeep];
        cols.forEach((col, i) => filmCase(st, x + 0.1 + i * 0.13, y + 0.16 + (i % 2) * 0.06, 0.02, col, { facing: 'x' }));
        st.box(x + w - 0.03, y, 0.02, 0.03, d, h, kraft);
        st.box(x, y + d - 0.03, 0.02, w, 0.03, h, kraft);
        st.line([x + w * 0.5, y + d + 0.001, h + 0.02], [x + w * 0.5, y + d + 0.001, h - 0.12], lt(C.coralLight, 0.2), Math.max(2, st.s / 14));
      });
    },
  },
};

const PAD = 6;

/** Draws one scene's things (without its slab) on a stage; for the picture and the tests. */
export function drawEmptyScene(st: Stage, scene: EmptyScene): void {
  SCENES[scene].draw(st);
  st.flush();
}

function extentOf(def: SceneDef): Extent {
  return { x0: -0.1, y0: -0.1, x1: def.w + 0.1, y1: def.d + 0.1, zt: def.zt, zb: -0.36 };
}

const cache = new Map<string, HTMLCanvasElement>();
const outlines = new Map<string, Bounds2 | null>();

/** One empty-state picture for a box and theme, drawn in the day's light (dimmed in dark mode). */
export function emptyPicture(w: number, h: number, dpr: number, pal: ClayPalette, scene: EmptyScene, hour: number): HTMLCanvasElement {
  const def = SCENES[scene];
  const evening = scene === 'tonight' && (hour >= 17 || hour < 7);
  const key = `${scene}|${w}x${h}@${dpr}|${pal.dark ? 'd' : 'l'}|${pal.coral}|${evening}`;
  const known = cache.get(key);
  if (known) return known;
  const env = { ...envAt(evening ? 19 : 13, pal.dark) };
  // Empty states sit on the page in the day's light; only the lamp in tonight's scene knows the hour.
  if (evening) env.ambient = pal.dark ? [160, 154, 176] : [236, 230, 236];
  else if (pal.dark) env.ambient = [172, 168, 174];
  const col = colorsFor(pal);
  const base: readonly Pt2[] = rr(0, 0, def.w, def.d, 0.24, 6);
  const draw = (st: Stage) => {
    st.prism(base, -0.16, 0.16, dk(col.linen, 0.06), { top: lt(col.linen, 0.35), edge: 0.35 });
    st.floorClip = null;
    def.draw(st);
    return base;
  };
  // Each scene's own outline, measured once, so every picture fills its box the same way.
  if (!outlines.has(scene)) outlines.set(scene, measure(extentOf(def), pal, env, col, draw));
  const outline = outlines.get(scene);
  const fit = outline ? fitBounds(outline, w, h, PAD) : fitExtent(extentOf(def), w, h, PAD);
  const out = render(w, h, dpr, pal, env, col, fit, draw);
  if (cache.size > 40) cache.clear();
  cache.set(key, out);
  return out;
}
