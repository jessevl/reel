/**
 * @file things.ts
 * @description The furniture and small things of Reel's clay pictures:
 * lamps that light the room, plants, a sofa with cushions and a throw, tables, rugs, a television
 * with its screen states, windows whose sky follows the hour, shelves and frames on the back walls, and Reel's own
 * pieces: a curled-up cat, a striped popcorn bucket, mugs that steam, film cases, a reel, a magnifier. Each piece
 * queues itself (Stage.add) at its plan position, so a scene draws back to front however it lists them.
 * Used by: emptyScenes.ts, floatingThings.ts.
 */
import type { Point3 } from '@frameer/clay';
import { mix } from '@frameer/icons/palette';
import { dk, lt, rgba, SCREEN, WARM, type RGB, LIGHT } from './colors';
import { TAU, circ, hsh, rr, type Stage } from './engine';

/* ---------- planes on the back walls ---------- */

/** A rectangle on the plane y = at (faces down-left), between x0 and x1. */
export const quadY = (x0: number, x1: number, z0: number, z1: number, at: number): Point3[] => [
  [x0, at, z0],
  [x1, at, z0],
  [x1, at, z1],
  [x0, at, z1],
];
/** A rectangle on the plane x = at (faces down-right), between y0 and y1. */
export const quadX = (y0: number, y1: number, z0: number, z1: number, at: number): Point3[] => [
  [at, y0, z0],
  [at, y1, z0],
  [at, y1, z1],
  [at, y0, z1],
];
const circY = (xc: number, zc: number, r: number, at: number, n = 22): Point3[] => Array.from({ length: n }, (_, i) => [xc + r * Math.cos((i / n) * TAU), at, zc + r * Math.sin((i / n) * TAU)] as const);

const shadeOf = (st: Stage, a: number) => (st.pal.dark ? `rgba(0,0,0,${a * 1.6})` : `rgba(70,48,28,${a})`);

/* ---------- light ---------- */

/** What a lit lamp does: a pool of its light on the floor, a wider wash, and a small halo. */
function glow(st: Stage, x: number, y: number, z: number, lvl: number, col: RGB = WARM, r = 2.6): void {
  const soft = col.map((v) => Math.round(v + (255 - v) * 0.3)) as unknown as RGB;
  st.light(x, y, Math.min(z, 0.5), { r: r * (0.6 + 0.5 * lvl), col: soft, a: Math.min(1, 0.1 + 0.95 * lvl) });
  st.light(x, y, 0.3, { r: 6.5, col: soft, a: 0.34 * Math.pow(lvl, 0.8) * (st.env.dark ? 0.5 : 1) });
  st.halo(x, y, z, 0.24 + 0.2 * lvl, col, (0.08 + 0.4 * lvl) * (st.env.night ? 1 : 0.6));
}

const lampShade = (st: Stage, lit: boolean) => (lit ? mix(st.col.cream, LIGHT.shadeGlow, 0.75) : st.col.cream);

export function floorLamp(st: Stage, x: number, y: number, lit: boolean): void {
  const { col } = st;
  st.add(x, y, () => {
    st.shadowC(x, y, 0.15, { h: 0.2, a: 0.18 });
    st.cyl(x, y, 0, 0.13, 0.025, col.graphite);
    st.cyl(x, y, 0.025, 0.016, 0.98, col.graphite);
    const sc = lampShade(st, lit);
    st.cone(x, y, 0.98, 0.21, 0.13, 0.27, sc, { topFill: lit ? LIGHT.white : lt(sc, 0.4) });
    if (lit) {
      st.emitC(x, y, 1.1, 0.21);
      glow(st, x, y, 1.1, 1);
    }
  });
}

/* ---------- plants ---------- */

function leaf(st: Stage, px: number, py: number, len: number, ang: number, wid: number, fill: string, vein?: string): void {
  const c = st.c;
  c.save();
  c.translate(px, py);
  c.rotate(ang);
  c.beginPath();
  c.moveTo(0, 0);
  c.quadraticCurveTo(len * 0.45, -wid, len, 0);
  c.quadraticCurveTo(len * 0.45, wid, 0, 0);
  c.fillStyle = fill;
  c.fill();
  if (vein) {
    c.beginPath();
    c.moveTo(len * 0.08, 0);
    c.lineTo(len * 0.9, 0);
    c.strokeStyle = vein;
    c.lineWidth = Math.max(0.5, st.s / 70);
    c.stroke();
  }
  c.restore();
}

const pot = (st: Stage, x: number, y: number, z: number, r: number, h: number, col: string) => st.cone(x, y, z, r * 0.78, r, h, col, { topFill: dk(st.col.walnut, 0.25) });

export type PlantKind = 'monstera' | 'snake' | 'trail' | 'herb' | 'tree';

export function plant(st: Stage, x: number, y: number, kind: PlantKind, o: { z?: number; k?: number; pot?: string; now?: boolean } = {}): void {
  const { col, s } = st;
  const draw = () => {
    const z = o.z ?? 0;
    const k = o.k ?? 1;
    const pc = o.pot ?? col.terracotta;
    if (!o.z) st.shadowC(x, y, 0.2 * k, { h: 0.5, a: 0.2 });
    const c = st.c;
    if (kind === 'monstera') {
      pot(st, x, y, z, 0.19 * k, 0.26 * k, pc);
      const [bx, by] = st.P(x, y, z + 0.26 * k);
      const L: [number, number, number, string][] = [
        [-2.5, 0.52, 0.2, col.leafDark],
        [-0.6, 0.5, 0.2, col.leafDark],
        [-1.95, 0.6, 0.22, col.leaf],
        [-1.15, 0.62, 0.23, col.leaf],
        [-2.85, 0.42, 0.18, col.leaf2],
        [-0.25, 0.42, 0.18, col.leaf2],
        [-1.55, 0.7, 0.24, col.leaf2],
      ];
      for (const [a, len, w, lc] of L) {
        const ex = bx + Math.cos(a) * len * 0.45 * s * k;
        const ey = by + Math.sin(a) * len * 0.45 * s * k;
        c.beginPath();
        c.moveTo(bx, by);
        c.lineTo(ex, ey);
        c.strokeStyle = col.leafDark;
        c.lineWidth = Math.max(0.8, s / 40);
        c.stroke();
        leaf(st, ex, ey, len * 0.62 * s * k, a, w * 0.62 * s * k, lc, dk(lc, 0.14));
      }
    } else if (kind === 'tree') {
      pot(st, x, y, z, 0.2 * k, 0.28 * k, pc);
      st.line([x, y, z + 0.28 * k], [x, y, z + 0.95 * k], col.walnut, Math.max(1.4, s / 22));
      const balls: [number, number, number, number, string][] = [
        [-0.12, 0.02, 0.98, 0.2, col.leafDark],
        [0.12, -0.06, 1.02, 0.2, col.leaf],
        [0, 0.1, 1.08, 0.22, col.leaf],
        [-0.05, -0.05, 1.26, 0.2, col.leaf2],
        [0.1, 0.08, 1.2, 0.17, col.leaf2],
      ];
      for (const [dx, dy, dz, r, bc] of balls) st.sph(x + dx * k, y + dy * k, z + dz * k, r * k, bc);
    } else if (kind === 'snake') {
      pot(st, x, y, z, 0.15 * k, 0.2 * k, pc);
      const [bx, by] = st.P(x, y, z + 0.2 * k);
      const L: [number, number, string][] = [
        [-1.95, 0.5, col.leafDark],
        [-1.2, 0.56, col.leafDark],
        [-1.72, 0.74, col.leaf],
        [-1.42, 0.66, col.leaf2],
        [-1.58, 0.84, col.leaf],
      ];
      for (const [a, len, lc] of L) leaf(st, bx + Math.cos(a) * 2, by, len * s * k, a, 0.055 * s * k, lc, lt(lc, 0.3));
    } else if (kind === 'trail') {
      pot(st, x, y, z, 0.1 * k, 0.12 * k, o.pot ?? col.cream);
      st.sph(x, y, z + 0.17 * k, 0.11 * k, col.leaf);
      st.sph(x + 0.07 * k, y + 0.03, z + 0.14 * k, 0.08 * k, col.leaf2);
      const [bx, by] = st.P(x, y, z + 0.12 * k);
      for (const [dx, len] of [
        [-0.12, 0.42],
        [0.1, 0.56],
        [0.02, 0.3],
      ] as const) {
        c.beginPath();
        c.moveTo(bx + dx * s * k, by);
        c.quadraticCurveTo(bx + dx * s * k * 1.8, by + len * s * k * 0.5, bx + dx * s * k * 1.4, by + len * s * k);
        c.strokeStyle = col.leaf;
        c.lineWidth = Math.max(0.8, (s * k) / 45);
        c.stroke();
        for (let i = 1; i <= 3; i++) {
          c.beginPath();
          c.arc(bx + dx * s * k * (1 + (0.5 * i) / 3), by + (len * s * k * i) / 3, 0.035 * s * k, 0, TAU);
          c.fillStyle = i % 2 ? col.leaf2 : col.leaf;
          c.fill();
        }
      }
    } else {
      pot(st, x, y, z, 0.07 * k, 0.09 * k, pc);
      st.sph(x, y, z + 0.14 * k, 0.08 * k, col.leaf2);
      st.sph(x + 0.04 * k, y - 0.02 * k, z + 0.17 * k, 0.06 * k, col.leaf);
    }
  };
  if (o.now) draw();
  else st.add(x, y, draw);
}

/* ---------- seating ---------- */

export const cushion = (st: Stage, x: number, y: number, z: number, w: number, d: number, h: number, col: string) => st.rbox(x, y, z, w, d, h, Math.min(w, d) * 0.28, col, { soft: 0.45 });

/** A sofa with its back along the right wall (y = y): its seat faces us, toward the bottom left. */
export function sofaN(st: Stage, x: number, y: number, w: number, d: number, o: { col?: string; pillows?: [number, string][]; on?: (seatZ: number, x0: number, x1: number, seatY: number) => void } = {}): void {
  const C = st.col;
  st.add(x + w / 2, y + d / 2, () => {
    const col = o.col ?? C.linen;
    const cu = lt(col, 0.3);
    st.shadowR(x, y, w, d, { h: 0.55 });
    st.rbox(x, y, 0.05, w, d, 0.2, 0.13, col);
    st.rbox(x + 0.02, y, 0.25, w - 0.04, 0.3, 0.5, 0.13, col, { soft: 0.3 });
    st.rbox(x, y + 0.06, 0.25, 0.22, d - 0.14, 0.26, 0.1, col);
    const n = Math.max(1, Math.round((w - 0.44) / 0.72));
    const cw = (w - 0.48) / n;
    for (let i = 0; i < n; i++) cushion(st, x + 0.24 + i * cw, y + 0.32, 0.25, cw - 0.03, d - 0.38, 0.11, cu);
    for (let i = 0; i < n; i++) st.rbox(x + 0.27 + i * cw, y + 0.26, 0.36, cw - 0.09, 0.17, 0.3, 0.07, cu, { soft: 0.35 });
    (o.pillows ?? []).forEach(([t, pc]) => st.rbox(x + 0.26 + t * (w - 0.8), y + 0.42, 0.36, 0.3, 0.13, 0.26, 0.06, pc, { soft: 0.45 }));
    o.on?.(0.36, x + 0.24, x + w - 0.24, y + 0.32 + (d - 0.38) / 2);
    st.rbox(x + w - 0.22, y + 0.06, 0.25, 0.22, d - 0.14, 0.26, 0.1, col);
  });
}

export function pouf(st: Stage, x: number, y: number, r: number, col: string): void {
  st.add(x, y, () => {
    st.shadowC(x, y, r, { h: 0.25 });
    st.prism(circ(x, y, r, 18), 0, 0.26, col, { soft: 0.45 });
    st.ring(x, y, 0.262, r * 0.55, dk(col, 0.12), Math.max(0.6, st.s / 55), 0.7);
  });
}

/* ---------- small things ---------- */

export function mug(st: Stage, x: number, y: number, z: number, col: string, steam = false): void {
  st.cyl(x, y, z, 0.042, 0.075, col, { topFill: dk(st.col.walnut, 0.35) });
  const [a, b] = st.P(x + 0.045, y, z + 0.04);
  const c = st.c;
  c.beginPath();
  c.arc(a, b, 0.022 * st.s, -Math.PI / 2, Math.PI / 2);
  c.strokeStyle = dk(col, 0.1);
  c.lineWidth = Math.max(0.8, st.s / 60);
  c.stroke();
  if (steam) wisps(st, x, y, z + 0.09, 0.8, 2);
}

/** Rising wisps of steam, drawn after the light pass so they stay crisp. */
export function wisps(st: Stage, x: number, y: number, z: number, k = 1, n = 3): void {
  const [a, b] = st.P(x, y, z);
  const s = st.s * k;
  const night = st.env.night || st.env.dark;
  st.post.push((o) => {
    o.save();
    o.lineCap = 'round';
    o.lineWidth = Math.max(0.8, s / 34);
    for (let j = 0; j < n; j++) {
      const x0 = a + (j - (n - 1) / 2) * 0.06 * s;
      const h = (0.26 - j * 0.04) * s;
      const g = o.createLinearGradient(0, b, 0, b - h);
      const c = night ? '255,255,255' : '150,140,135';
      g.addColorStop(0, `rgba(${c},0)`);
      g.addColorStop(0.3, `rgba(${c},${night ? 0.5 : 0.55})`);
      g.addColorStop(1, `rgba(${c},0)`);
      o.beginPath();
      o.moveTo(x0, b);
      o.bezierCurveTo(x0 + 0.05 * s, b - h * 0.3, x0 - 0.05 * s, b - h * 0.6, x0 + 0.01 * s, b - h);
      o.strokeStyle = g;
      o.stroke();
    }
    o.restore();
  });
}

/** A striped popcorn bucket, heaped. */
export function popcorn(st: Stage, x: number, y: number, z: number, k = 1, full = true): void {
  const { col, c } = st;
  const r0 = 0.075 * k;
  const r1 = 0.105 * k;
  const h = 0.17 * k;
  st.cone(x, y, z, r0, r1, h, col.white, { topFill: dk(col.cream, 0.08) });
  const [cx, cy, rx0, ry0] = st.K.ell(x, y, z, r0);
  const [, ty, rx1, ry1] = st.K.ell(x, y, z + h, r1);
  const at = (rx: number, ry: number, yy: number, th: number): [number, number] => [cx + rx * Math.cos(th), yy + ry * Math.sin(th)];
  const n = 8;
  for (let i = 0; i < n; i += 2) {
    const a0 = (i / n) * Math.PI;
    const a1 = ((i + 1) / n) * Math.PI;
    c.beginPath();
    c.moveTo(...at(rx0, ry0, cy, a0));
    c.lineTo(...at(rx0, ry0, cy, a1));
    c.lineTo(...at(rx1, ry1, ty, a1));
    c.lineTo(...at(rx1, ry1, ty, a0));
    c.closePath();
    const shade = Math.abs(Math.cos((a0 + a1) / 2));
    c.fillStyle = mix(col.coral, dk(col.coral, 0.15), (a0 + a1) / 2 < Math.PI / 2 ? 0 : shade * 0.8);
    c.fill();
  }
  if (!full) return;
  const kernels: [number, number, number][] = [
    [0, 0, 0.05],
    [-0.05, 0.02, 0.03],
    [0.05, -0.02, 0.035],
    [0.02, 0.05, 0.03],
    [-0.03, -0.05, 0.035],
    [0.06, 0.04, 0.02],
    [-0.06, -0.01, 0.02],
    [0.01, -0.01, 0.075],
    [-0.02, 0.03, 0.06],
    [0.035, 0.01, 0.06],
  ];
  kernels.forEach(([dx, dy, dz], i) => st.sph(x + dx * k, y + dy * k, z + h + dz * k, (0.032 + hsh(i) * 0.012) * k, i % 3 === 0 ? col.butter : col.popcorn));
}

/** An empty bowl: a deep cone with its hollow shaded inside. */
export function bowl(st: Stage, x: number, y: number, z: number, k = 1, col = st.col.cream): void {
  const h = 0.1 * k;
  st.cone(x, y, z, 0.07 * k, 0.15 * k, h, col, { topFill: lt(col, 0.2) });
  const [cx, cy, rx, ry] = st.K.ell(x, y, z + h, 0.13 * k);
  const c = st.c;
  const g = c.createLinearGradient(cx, cy - ry, cx, cy + ry);
  g.addColorStop(0, dk(col, 0.22));
  g.addColorStop(1, dk(col, 0.04));
  c.beginPath();
  c.ellipse(cx, cy, rx, ry, 0, 0, TAU);
  c.fillStyle = g;
  c.fill();
}

export function remote(st: Stage, x: number, y: number, z: number): void {
  st.rbox(x, y, z, 0.14, 0.05, 0.02, 0.02, st.col.graphite);
  st.disc(x + 0.03, y + 0.025, z + 0.021, 0.012, st.col.coral);
}

/** A film case standing on its spine edge or lying down: a thin rounded block with a label band. */
export function filmCase(st: Stage, x: number, y: number, z: number, col: string, o: { lying?: boolean; facing?: 'x' | 'y' } = {}): void {
  const C = st.col;
  if (o.lying) {
    st.rbox(x, y, z, 0.42, 0.3, 0.05, 0.02, col);
    st.fill(quadX(y + 0.04, y + 0.26, z + 0.012, z + 0.038, x + 0.421), lt(col, 0.55), false);
    return;
  }
  if (o.facing === 'x') {
    st.rbox(x, y, z, 0.06, 0.3, 0.42, 0.015, col);
    st.fill(quadX(y + 0.02, y + 0.28, z + 0.3, z + 0.36, x + 0.061), lt(col, 0.55), false);
    return;
  }
  st.rbox(x, y, z, 0.3, 0.06, 0.42, 0.015, col);
  st.fill(quadY(x + 0.02, x + 0.28, z + 0.3, z + 0.36, y + 0.061), lt(col, 0.55), false);
  st.fill(quadY(x + 0.08, x + 0.22, z + 0.1, z + 0.22, y + 0.061), mix(col, C.cream, 0.3), false);
}

/** A film reel standing up, facing down-left. */
export function reel(st: Stage, x: number, y: number, z: number, r: number): void {
  const C = st.col;
  const c = st.c;
  const yy = y;
  const face = circY(x, z + r, r, yy + 0.04, 28);
  st.fill(circY(x, z + r, r, yy, 28), dk(C.graphite, 0.1));
  st.fill(face, C.steel);
  st.fill(circY(x, z + r, r * 0.86, yy + 0.041, 24), dk(C.ink, 0.05));
  for (let i = 0; i < 5; i++) {
    const a = (i / 5) * TAU + 0.3;
    st.fill(circY(x + Math.cos(a) * r * 0.5, z + r + Math.sin(a) * r * 0.5, r * 0.2, yy + 0.042, 14), C.steel);
  }
  st.fill(circY(x, z + r, r * 0.12, yy + 0.043, 12), C.coral);
  // A loose end of film.
  const [a, b] = st.P(x + r * 0.7, yy + 0.04, z + r * 0.15);
  c.beginPath();
  c.moveTo(a, b);
  c.quadraticCurveTo(a + r * st.s * 0.6, b + r * st.s * 0.4, a + r * st.s * 1.1, b + r * st.s * 0.15);
  c.strokeStyle = C.ink;
  c.lineWidth = Math.max(1.4, st.s / 22);
  c.lineCap = 'round';
  c.stroke();
}

/** A curled-up sleeping cat (ginger by default), with a tail around it; the sleep marks float above. */
export function cat(st: Stage, x: number, y: number, z: number, k = 1, o: { col?: string; zzz?: boolean } = {}): void {
  const C = st.col;
  const c = st.c;
  const fur = o.col ?? C.ginger;
  const [cx, cy] = st.P(x, y, z + 0.07 * k);
  const S = st.s * k;
  // Body: a plump oval with a lit top.
  const body = (rx: number, ry: number, dx: number, dy: number, f: string, hi: string) => {
    const g = c.createRadialGradient(cx + dx - rx * 0.3, cy + dy - ry * 0.5, ry * 0.1, cx + dx, cy + dy, rx);
    g.addColorStop(0, hi);
    g.addColorStop(1, f);
    c.beginPath();
    c.ellipse(cx + dx, cy + dy, rx, ry, -0.12, 0, TAU);
    c.fillStyle = g;
    c.fill();
  };
  // Contact shadow.
  c.save();
  c.beginPath();
  c.ellipse(cx + 0.02 * S, cy + 0.07 * S, 0.2 * S, 0.06 * S, 0, 0, TAU);
  c.fillStyle = shadeOf(st, 0.16);
  c.fill();
  c.restore();
  body(0.19 * S, 0.105 * S, 0, 0, dk(fur, 0.12), lt(fur, 0.32));
  // Stripes across the back.
  c.save();
  c.beginPath();
  c.ellipse(cx, cy, 0.19 * S, 0.105 * S, -0.12, 0, TAU);
  c.clip();
  c.strokeStyle = dk(fur, 0.16);
  c.lineWidth = Math.max(1, 0.022 * S);
  c.lineCap = 'round';
  for (let i = -2; i <= 2; i++) {
    c.beginPath();
    c.moveTo(cx + i * 0.06 * S - 0.02 * S, cy - 0.11 * S);
    c.quadraticCurveTo(cx + i * 0.06 * S + 0.02 * S, cy - 0.04 * S, cx + i * 0.06 * S, cy - 0.01 * S);
    c.stroke();
  }
  c.restore();
  // Tail curling round the front.
  c.beginPath();
  c.moveTo(cx + 0.17 * S, cy + 0.02 * S);
  c.quadraticCurveTo(cx + 0.1 * S, cy + 0.13 * S, cx - 0.1 * S, cy + 0.09 * S);
  c.strokeStyle = dk(fur, 0.05);
  c.lineWidth = Math.max(1.6, 0.05 * S);
  c.lineCap = 'round';
  c.stroke();
  c.beginPath();
  c.arc(cx - 0.1 * S, cy + 0.09 * S, Math.max(0.8, 0.026 * S), 0, TAU);
  c.fillStyle = lt(fur, 0.45);
  c.fill();
  // Head tucked in at the left, ears up.
  const hx = cx - 0.15 * S;
  const hy = cy + 0.0 * S;
  const hr = 0.075 * S;
  for (const [ex, tilt] of [
    [-0.55, -0.35],
    [0.35, 0.25],
  ] as const) {
    c.beginPath();
    c.moveTo(hx + ex * hr - 0.35 * hr, hy - 0.55 * hr);
    c.lineTo(hx + ex * hr + tilt * hr * 0.5, hy - 1.45 * hr);
    c.lineTo(hx + ex * hr + 0.45 * hr, hy - 0.62 * hr);
    c.closePath();
    c.fillStyle = dk(fur, 0.08);
    c.fill();
  }
  const g = c.createRadialGradient(hx - hr * 0.3, hy - hr * 0.4, hr * 0.1, hx, hy, hr);
  g.addColorStop(0, lt(fur, 0.35));
  g.addColorStop(1, dk(fur, 0.06));
  c.beginPath();
  c.arc(hx, hy, hr, 0, TAU);
  c.fillStyle = g;
  c.fill();
  // Closed eyes: two small arcs.
  c.strokeStyle = dk(fur, 0.55);
  c.lineWidth = Math.max(0.7, 0.012 * S);
  for (const ex of [-0.38, 0.22]) {
    c.beginPath();
    c.arc(hx + ex * hr, hy + 0.05 * hr, 0.17 * hr, 0.15 * Math.PI, 0.85 * Math.PI);
    c.stroke();
  }
  c.beginPath();
  c.arc(hx - 0.08 * hr, hy + 0.38 * hr, 0.07 * hr, 0, TAU);
  c.fillStyle = C.coralLight;
  c.fill();
  if (o.zzz) {
    const night = st.env.night || st.env.dark;
    st.post.push((p) => {
      p.save();
      p.fillStyle = night ? 'rgba(255,255,255,.75)' : rgba(C.graphite, 0.55);
      p.textAlign = 'center';
      [
        [0, 0, 0.09],
        [0.07, -0.09, 0.07],
        [0.13, -0.16, 0.055],
      ].forEach(([dx, dy, size]) => {
        p.font = `600 ${Math.max(6, size * S)}px system-ui, sans-serif`;
        p.fillText('z', hx - 0.02 * S + dx * S, hy - 0.16 * S + dy * S);
      });
      p.restore();
    });
  }
}

/* ---------- rugs and the back walls ---------- */

export function rug(st: Stage, x: number, y: number, w: number, d: number, o: { col?: string; line?: string; stripes?: boolean; r?: number } = {}): void {
  const col = o.col ?? st.col.blush;
  st.add(
    x,
    y,
    () => {
      const pts = rr(x, y, w, d, o.r ?? 0.12, 5);
      st.shadow(pts, { h: 0.06, a: 0.14, blur: 0.05 });
      st.prism(pts, 0.004, 0.022, col, { top: col, flat: true });
      const c = st.c;
      c.save();
      c.clip(st.path(pts.map((p) => [p[0], p[1], 0.027] as const)));
      const inner = rr(x + 0.14, y + 0.14, w - 0.28, d - 0.28, (o.r ?? 0.12) * 0.7, 5).map((p) => [p[0], p[1], 0.027] as const);
      c.strokeStyle = o.line ?? lt(col, 0.55);
      c.lineWidth = Math.max(1, st.s / 30);
      c.stroke(st.path(inner));
      if (o.stripes) for (let i = 1; i < 7; i++) st.line([x + 0.28, y + (d * i) / 7, 0.027], [x + w - 0.28, y + (d * i) / 7, 0.027], i % 2 ? (o.line ?? lt(col, 0.55)) : dk(col, 0.08), Math.max(1, st.s / 26), 0.85);
      c.restore();
    },
    -40,
  );
}

/* ---------- the television ---------- */

export type TvState = 'off' | 'on' | 'loading' | 'static';

/** Where a lit screen is, so a picture can make it flicker over the cached image. */
export interface ScreenMark {
  x: number;
  y: number;
  r: number;
}

/**
 * A television on the right wall (y = 0), screen toward us. On: a warm film frame (hills under a low sun) with a
 * progress line, giving light to the room; loading: a coral download bar on a dark screen; static: grey snow.
 */
export function tvY(st: Stage, x0: number, x1: number, z0: number, z1: number, state: TvState, at = 0.014): ScreenMark | null {
  const C = st.col;
  const c = st.c;
  st.box(x0, at, z0, x1 - x0, 0.05, z1 - z0, C.ink, { flat: true });
  const yy = at + 0.052;
  const q = quadY(x0 + 0.03, x1 - 0.03, z0 + 0.03, z1 - 0.03, yy);
  const pth = st.path(q);
  const uv = (u: number, v: number): Point3 => [x0 + 0.03 + (x1 - x0 - 0.06) * u, yy + 0.001, z0 + 0.03 + (z1 - z0 - 0.06) * v];
  const cx = (x0 + x1) / 2;
  const cz = (z0 + z1) / 2;
  if (state === 'off') {
    st.fill(q, C.screen);
    c.save();
    c.clip(pth);
    c.globalAlpha = 0.12;
    st.fill([uv(0, 1), uv(0.45, 1), uv(0, 0.1)], LIGHT.white, false);
    c.restore();
    return null;
  }
  if (state === 'static') {
    st.fill(q, LIGHT.screenEdge);
    c.save();
    c.clip(pth);
    for (let i = 0; i < 160; i++) {
      const [px, py] = st.P(...uv(hsh(i * 1.7), hsh(i * 3.3 + 1)));
      c.fillStyle = hsh(i * 7.1) > 0.5 ? 'rgba(255,255,255,.7)' : 'rgba(20,20,24,.5)';
      c.fillRect(px, py, Math.max(1, st.s / 50), Math.max(1, st.s / 70));
    }
    for (let i = 0; i < 4; i++) st.fill([uv(0, 0.2 + i * 0.2), uv(1, 0.2 + i * 0.2), uv(1, 0.23 + i * 0.2), uv(0, 0.23 + i * 0.2)], 'rgba(255,255,255,.25)', false);
    c.restore();
    st.emit(pth, LIGHT.screenSheen);
    st.light(cx, 0.6, 0.4, { r: 1.6, col: [200, 205, 220], a: 0.4 });
    return { x: cx, y: yy, r: (x1 - x0) * 0.5 };
  }
  if (state === 'loading') {
    st.fill(q, LIGHT.screenOff);
    c.save();
    c.clip(pth);
    st.fill([uv(0.18, 0.4), uv(0.82, 0.4), uv(0.82, 0.47), uv(0.18, 0.47)], 'rgba(255,255,255,.18)', false);
    st.fill([uv(0.18, 0.4), uv(0.56, 0.4), uv(0.56, 0.47), uv(0.18, 0.47)], C.coral, false);
    // A small download arrow above the bar.
    st.fill([uv(0.47, 0.78), uv(0.53, 0.78), uv(0.53, 0.64), uv(0.57, 0.64), uv(0.5, 0.55), uv(0.43, 0.64), uv(0.47, 0.64)], C.coralLight, false);
    c.restore();
    st.emit(pth, LIGHT.screenDim);
    st.light(cx, 0.6, 0.4, { r: 1.5, col: [255, 170, 150], a: 0.35 });
    st.halo(cx, yy, cz, 0.5, [255, 150, 130], 0.2);
    return { x: cx, y: yy, r: (x1 - x0) * 0.5 };
  }
  const g = st.K.grad(uv(0, 1), uv(0, 0), LIGHT.filmSky, LIGHT.filmSun);
  g.addColorStop(0.55, LIGHT.filmMid);
  c.fillStyle = g;
  c.fill(pth);
  c.save();
  c.clip(pth);
  const sun = st.P(...uv(0.64, 0.42));
  c.beginPath();
  c.arc(sun[0], sun[1], 0.075 * st.s, 0, TAU);
  c.fillStyle = LIGHT.filmGlow;
  c.fill();
  st.fill([uv(0, 0), uv(1, 0), uv(1, 0.32), uv(0.72, 0.42), uv(0.45, 0.3), uv(0.2, 0.36), uv(0, 0.3)], 'rgba(30,26,48,.6)', false);
  st.fill([uv(0, 0), uv(1, 0), uv(1, 0.16), uv(0.6, 0.22), uv(0.3, 0.14), uv(0, 0.2)], 'rgba(20,18,34,.7)', false);
  st.line(uv(0.06, 0.07), uv(0.94, 0.07), 'rgba(255,255,255,.35)', st.lw(1.4));
  st.line(uv(0.06, 0.07), uv(0.58, 0.07), C.coralLight, st.lw(1.4));
  c.restore();
  st.emit(pth, LIGHT.white);
  st.light(cx, 0.75, 0.3, { r: 2.6, col: SCREEN, a: 0.5 });
  st.light(cx, 0.3, cz, { r: 1.2, col: SCREEN, a: 0.5 });
  st.halo(cx, yy, cz, 0.7, SCREEN, 0.32);
  return { x: cx, y: yy, r: (x1 - x0) * 0.5 };
}
