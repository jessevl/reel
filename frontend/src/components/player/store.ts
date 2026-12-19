/**
 * @file store.ts
 * @description What the player screen shows, in one Zustand store the controller writes and the components read:
 * the plan, media time (always media time: stream time + start_at, or the Chromecast's time while casting), play
 * state, buffered ranges, the chosen subtitle and its timing change, menus, AirPlay and Cast. Rules: only the controller (and the small UI
 * toggles below) write it; `reset` runs when a player starts, so a new episode never shows the last one's state.
 * Volume and subtitle size are remembered on this device (KEYS.volume, KEYS.subtitleSize).
 * Used by: controller.ts and every player component.
 */
import { create } from 'zustand';
import type { PlayPlan, TvDevice } from '@/api/types';
import { KEYS } from '@/lib/storage-keys';
import { isSubtitleSize, type Engine, type SubtitleSize } from './model';

/** 'report' is the Report a problem sheet (ReportSheet.tsx); 'timing' is Subtitle timing (Timing.tsx). */
export type Panel = null | 'info' | 'subtitles' | 'audio' | 'speed' | 'report' | 'timing' | 'tv';

/** A subtitle timing change in this player: seconds (later is positive) and a frame-rate change (0 = none). */
export interface SubtitleTiming {
  offset: number;
  fpsFrom: number;
  fpsTo: number;
}

export const NO_TIMING: SubtitleTiming = { offset: 0, fpsFrom: 0, fpsTo: 0 };
export type CastPhase = 'unavailable' | 'available' | 'connecting' | 'casting';

export interface Fault {
  message: string;
  /** The file itself would not play (offer VLC and Infuse), as opposed to a stream that stopped (offer a retry). */
  decode: boolean;
}

export interface PlayerState {
  status: 'loading' | 'ready' | 'error';
  error: string | null;
  fault: Fault | null;
  plan: PlayPlan | null;
  engine: Engine;
  time: number;
  duration: number;
  paused: boolean;
  ended: boolean;
  waiting: boolean;
  started: boolean;
  buffered: [number, number][];
  resumeAt: number | null;
  subtitle: string | null;
  /** The timing change applied to the subtitle on screen (Subtitle timing; only this player until saved). */
  timing: SubtitleTiming;
  audioStream: number | null;
  rate: number;
  volume: number;
  muted: boolean;
  subtitleSize: SubtitleSize;
  fullscreen: boolean;
  pip: boolean;
  controls: boolean;
  panel: Panel;
  airplay: { available: boolean; active: boolean };
  /** Playing elsewhere: a Chromecast, or (kind 'tv') a TV the server commands. */
  cast: { phase: CastPhase; device: string; plan: PlayPlan | null; kind?: 'tv' };
  /** The TVs paired with Reel, for the Play on TV button. */
  tvs: TvDevice[];
  setPanel: (panel: Panel) => void;
  togglePanel: (panel: Exclude<Panel, null>) => void;
  setControls: (visible: boolean) => void;
  setSubtitleSize: (size: SubtitleSize) => void;
  reset: () => void;
}

function storedVolume(): number {
  try {
    const v = Number(localStorage.getItem(KEYS.volume));
    return localStorage.getItem(KEYS.volume) !== null && Number.isFinite(v) ? Math.min(1, Math.max(0, v)) : 1;
  } catch {
    return 1;
  }
}

function storedSubtitleSize(): SubtitleSize {
  try {
    const v = localStorage.getItem(KEYS.subtitleSize);
    return isSubtitleSize(v) ? v : 'm';
  } catch {
    return 'm';
  }
}

export function rememberVolume(volume: number): void {
  try {
    localStorage.setItem(KEYS.volume, String(Math.round(volume * 100) / 100));
  } catch {
    /* private mode */
  }
}

const fresh = () => ({
  status: 'loading' as const,
  error: null,
  fault: null,
  plan: null,
  engine: 'none' as Engine,
  time: 0,
  duration: 0,
  paused: true,
  ended: false,
  waiting: false,
  started: false,
  buffered: [],
  resumeAt: null,
  subtitle: null,
  timing: NO_TIMING,
  audioStream: null,
  rate: 1,
  volume: storedVolume(),
  muted: false,
  subtitleSize: storedSubtitleSize(),
  fullscreen: false,
  pip: false,
  controls: true,
  panel: null,
  airplay: { available: false, active: false },
  cast: { phase: 'unavailable' as CastPhase, device: '', plan: null },
  tvs: [] as TvDevice[],
});

export const usePlayer = create<PlayerState>((set, get) => ({
  ...fresh(),
  setPanel: (panel) => set({ panel, controls: true }),
  togglePanel: (panel) => set({ panel: get().panel === panel ? null : panel, controls: true }),
  setControls: (controls) => set(controls ? { controls } : { controls, panel: null }),
  setSubtitleSize: (subtitleSize) => {
    try {
      localStorage.setItem(KEYS.subtitleSize, subtitleSize);
    } catch {
      /* private mode */
    }
    set({ subtitleSize });
  },
  reset: () => set(fresh()),
}));
