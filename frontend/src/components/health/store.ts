/**
 * @file store.ts
 * @description Reel's health for admins, in one place: the last report of the checks (GET /v1/health/checks), Check
 * now, and `useHealthSummary()`, the small hook the rest of the app reads (Tonight's line, the Health row's count in
 * Settings' pane, and the dot on Settings in the rail). While anything shows it, the report is read again every
 * minute in a visible tab; the server runs the checks every 5 minutes.
 * Rules: people who are not admins never ask (the server would refuse) and read nothing; a failed read keeps the last
 * report. The store forgets the report when another person signs in.
 * Used by: HealthScreen, HealthLine (Tonight), SettingsNav; the shell's rail dot (useHealthSummary().needsYou > 0).
 */
import { useEffect } from 'react';
import { create } from 'zustand';
import { reelStatus } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { HealthReport, HealthRow, HealthSummary } from '@/api/types';
import { useAuth, useIsAdmin } from '@/stores/auth';

interface HealthStore {
  report: HealthReport | null;
  error: string | null;
  checking: boolean;
  load: () => Promise<void>;
  /** Runs every check now; the answer replaces the report. */
  checkNow: () => Promise<void>;
}

export const useHealthStore = create<HealthStore>((set, get) => ({
  report: null,
  error: null,
  checking: false,
  load: async () => {
    try {
      set({ report: await reelStatus.health(), error: null });
    } catch (err) {
      set({ error: messageOf(err) });
    }
  },
  checkNow: async () => {
    if (get().checking) return;
    set({ checking: true });
    try {
      set({ report: await reelStatus.checkNow(), error: null, checking: false });
    } catch (err) {
      set({ error: messageOf(err), checking: false });
    }
  },
}));

useAuth.subscribe((s, prev) => {
  if (s.me?.person.id !== prev.me?.person.id) useHealthStore.setState({ report: null, error: null });
});

const EVERY = 60_000;
let watchers = 0;
let timer: number | undefined;

function tick() {
  if (document.visibilityState === 'visible') void useHealthStore.getState().load();
}

function onVisible() {
  if (document.visibilityState === 'visible') tick();
}

/** Keeps the report fresh while at least one screen watches it. */
function watch(): () => void {
  watchers += 1;
  if (watchers === 1) {
    tick();
    timer = window.setInterval(tick, EVERY);
    document.addEventListener('visibilitychange', onVisible);
  }
  return () => {
    watchers -= 1;
    if (watchers === 0) {
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisible);
    }
  };
}

export interface HealthAtAGlance {
  /** Null until the first answer, and always for people who are not admins. */
  summary: HealthSummary | null;
  /** How many problems need a person (0 for non-admins). */
  needsYou: number;
  /** The first problem, for a one-line mention ("OpenSubtitles refused its key"). */
  first: HealthRow | null;
}

/**
 * Reel's health at a glance, for admins: `needsYou > 0` is the dot on Settings in the rail and the count beside
 * Health in Settings' pane. Mounting it keeps the report fresh (shared by every caller).
 */
export function useHealthSummary(): HealthAtAGlance {
  const admin = useIsAdmin();
  const summary = useHealthStore((s) => s.report?.summary ?? null);
  useEffect(() => (admin ? watch() : undefined), [admin]);
  if (!admin || !summary) return { summary: null, needsYou: 0, first: null };
  return { summary, needsYou: summary.needs_you, first: summary.first ?? null };
}
