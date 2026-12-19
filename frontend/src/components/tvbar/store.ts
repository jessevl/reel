/**
 * @file store.ts
 * @description What a paired TV plays, for the bar that stays on every page of the app (TvBar): one Zustand store that
 * reads GET /v1/tv/devices and sends the remote-control actions (pause, resume, seek, stop). The server drives the TV
 * (Play on TV), so this works after a reload, from another device, and after the TV moved on to the next episode.
 * Rules:
 * - Looks every 2 s while a TV plays Reel, every 20 s otherwise, every 60 s when no TV is paired, and not at all while
 *   the page is hidden (one look as soon as it shows again, and one when the shell mounts, e.g. on leaving the player).
 * - The position runs on between answers from the moment it was read (`shownPosition`).
 * - Skips gather for 700 ms into one seek: every seek starts the TV's stream again (tvOS has no seek for a sender).
 * - A look that set out before an action, or lands while one is on its way, is dropped: it would undo the action.
 * - A TV that stopped, ended or failed leaves the bar (the list only names loading, playing and paused TVs).
 * Used by: TvBar.tsx, AppShell (useTvWatch).
 */
import { useEffect } from 'react';
import { create } from 'zustand';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { TvDevice, TvNow } from '@/api/types';
import { toast } from '@/stores/toast';

export const POLL_PLAYING = 2_000;
export const POLL_IDLE = 20_000;
export const POLL_NONE = 60_000;
export const SKIP_GATHER = 700;

export interface TvBarState {
  /** The TV the bar shows, when one plays Reel. */
  device: { id: string; name: string } | null;
  now: TvNow | null;
  /** Date.now() when `now` was read. */
  at: number;
  /** Paired TVs, as last read (0 before the first look). */
  paired: number;
  /** Where gathered skips will seek to, while they gather. */
  skipTo: number | null;
}

export const useTvBar = create<TvBarState>(() => ({ device: null, now: null, at: 0, paired: 0, skipTo: null }));

const LIVE: ReadonlySet<TvNow['state']> = new Set(['loading', 'playing', 'paused']);

/** The TV to show: the one shown already while it still plays Reel, else a playing one, else loading, else paused. */
export function pickTv(devices: TvDevice[], current: string | null): TvDevice | null {
  const live = devices.filter((d) => d.now && LIVE.has(d.now.state));
  const kept = live.find((d) => d.id === current);
  if (kept) return kept;
  const rank = (d: TvDevice) => ['playing', 'loading', 'paused'].indexOf(d.now?.state ?? '');
  return [...live].sort((a, b) => rank(a) - rank(b))[0] ?? null;
}

/** Media time now: the last read position, run on while the TV plays. */
export function shownPosition(s: Pick<TvBarState, 'now' | 'at' | 'skipTo'>, at = Date.now()): number {
  const now = s.now;
  if (!now) return 0;
  if (s.skipTo !== null) return s.skipTo;
  const run = now.state === 'playing' ? Math.max(0, (at - s.at) / 1000) : 0;
  const t = now.position + run;
  return now.duration > 0 ? Math.min(t, now.duration) : t;
}

let busy = 0;
/** Counts actions sent, so a look that set out before one does not land after it. */
let sent = 0;
let looking = false;
let skipTimer: number | undefined;

function apply(now: TvNow): void {
  if (!LIVE.has(now.state)) {
    if (now.state === 'failed') toast.error(now.error || `${now.device || 'The TV'} could not play this.`);
    clearTimeout(skipTimer);
    useTvBar.setState({ device: null, now: null, skipTo: null });
    return;
  }
  useTvBar.setState((s) => ({ device: s.device ?? { id: now.device_id, name: now.device }, now, at: Date.now() }));
}

/** Reads the paired TVs once; what they play replaces what the bar shows, unless an action is on its way. */
export async function lookAtTvs(): Promise<void> {
  if (looking) return;
  looking = true;
  const before = sent;
  try {
    const { devices } = await reel.tvs();
    if (busy > 0 || sent !== before) return;
    const tv = pickTv(devices, useTvBar.getState().device?.id ?? null);
    if (!tv?.now) {
      clearTimeout(skipTimer);
      useTvBar.setState({ device: null, now: null, skipTo: null, paired: devices.length });
      return;
    }
    useTvBar.setState((s) => ({ device: { id: tv.id, name: tv.name }, now: tv.now, at: Date.now(), paired: devices.length, skipTo: s.device?.id === tv.id ? s.skipTo : null }));
  } catch {
    /* not signed in any more, or the server is away: the next look tries again */
  } finally {
    looking = false;
  }
}

type Action = Parameters<typeof reel.tvControl>[1];

function send(action: Action, optimistic?: Partial<TvNow>): void {
  const { device, now } = useTvBar.getState();
  if (!device || !now) return;
  if (optimistic) useTvBar.setState({ now: { ...now, ...optimistic }, at: Date.now() });
  busy++;
  sent++;
  reel
    .tvControl(device.id, action)
    .then((answer) => {
      if (useTvBar.getState().device?.id === device.id) apply(answer);
    })
    .catch((err: unknown) => {
      toast.error(messageOf(err));
      void lookAtTvs();
    })
    .finally(() => {
      busy--;
    });
}

export function togglePlay(): void {
  const { now } = useTvBar.getState();
  if (!now || now.state === 'loading') return;
  if (now.state === 'paused') send({ action: 'resume' }, { state: 'playing' });
  else send({ action: 'pause' }, { state: 'paused', position: shownPosition(useTvBar.getState()) });
}

export function seek(position: number): void {
  const { now } = useTvBar.getState();
  if (!now) return;
  clearTimeout(skipTimer);
  const target = Math.max(0, now.duration > 1 ? Math.min(position, now.duration - 1) : position);
  useTvBar.setState({ skipTo: null });
  send({ action: 'seek', position: target }, { state: 'loading', position: target });
}

/** Back or forward by `seconds`; taps close together become one seek. */
export function skip(seconds: number): void {
  const s = useTvBar.getState();
  if (!s.now) return;
  const from = shownPosition(s);
  const top = s.now.duration > 1 ? s.now.duration - 1 : Number.POSITIVE_INFINITY;
  const target = Math.max(0, Math.min(top, from + seconds));
  useTvBar.setState({ skipTo: target });
  clearTimeout(skipTimer);
  skipTimer = window.setTimeout(() => seek(target), SKIP_GATHER);
}

export function stopTv(): void {
  const { device } = useTvBar.getState();
  if (!device) return;
  clearTimeout(skipTimer);
  busy++;
  sent++;
  // The bar goes at once; the TV's answer only matters when it refuses.
  useTvBar.setState({ device: null, now: null, skipTo: null });
  reel
    .tvControl(device.id, { action: 'stop' })
    .catch((err: unknown) => {
      toast.error(messageOf(err));
    })
    .finally(() => {
      busy--;
      void lookAtTvs();
    });
}

/** How long until the next look, from what the bar knows now. */
export function nextLook(s: Pick<TvBarState, 'now' | 'paired'>): number {
  if (s.now) return s.now.state === 'paused' ? POLL_IDLE / 2 : POLL_PLAYING;
  return s.paired === 0 ? POLL_NONE : POLL_IDLE;
}

/** Keeps the store current while the shell is on screen. */
export function useTvWatch(): void {
  useEffect(() => {
    let timer: number | undefined;
    let stopped = false;
    const loop = async () => {
      window.clearTimeout(timer);
      if (stopped || document.visibilityState === 'hidden') return;
      await lookAtTvs();
      if (stopped) return;
      timer = window.setTimeout(() => void loop(), nextLook(useTvBar.getState()));
    };
    const onVisible = () => {
      if (document.visibilityState === 'visible') void loop();
      else window.clearTimeout(timer);
    };
    void loop();
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      stopped = true;
      window.clearTimeout(timer);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, []);
}
