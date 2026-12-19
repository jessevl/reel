/**
 * @file activitySummary.ts
 * @description What the rail shows on Activity: the average progress of what is downloading (a ring) and how many
 * things need someone (a count). Read from GET /v1/activity every 15 s while something downloads, every 60 s
 * otherwise, never while the tab is hidden; one poll for the whole app however many places read it.
 * Used by: AppShell (the rail and the phone tab bar).
 */
import { useEffect } from 'react';
import { create } from 'zustand';
import { reel } from '@/api/reel';
import type { Activity } from '@/api/types';

export interface ActivitySummary {
  /** 0..1 average progress of downloads, or null when nothing downloads. */
  progress: number | null;
  /** Failed grabs waiting for a decision, plus open problems when the server reports them. */
  needsYou: number;
}

export function summarize(a: Activity): ActivitySummary {
  const downloading = a.active.filter((g) => g.state === 'downloading');
  const progress = downloading.length ? downloading.reduce((n, g) => n + Math.max(0, Math.min(100, g.progress)), 0) / downloading.length / 100 : null;
  const extra = (a as Activity & { problems_open?: number }).problems_open ?? 0;
  return { progress, needsYou: a.needs_you.length + extra };
}

const useStore = create<ActivitySummary>(() => ({ progress: null, needsYou: 0 }));

let users = 0;
let timer: number | undefined;
async function poll() {
  window.clearTimeout(timer);
  let delay = 60_000;
  try {
    const s = summarize(await reel.activity());
    useStore.setState(s);
    if (s.progress !== null) delay = 15_000;
  } catch {
    // The rail keeps what it showed; Activity itself says what went wrong.
  }
  if (users > 0 && !document.hidden) timer = window.setTimeout(() => void poll(), delay);
}
const onVisibility = () => {
  if (document.hidden) window.clearTimeout(timer);
  else void poll();
};

/** The summary, kept fresh while at least one component uses it. */
export function useActivitySummary(): ActivitySummary {
  useEffect(() => {
    users += 1;
    if (users === 1) {
      document.addEventListener('visibilitychange', onVisibility);
      void poll();
    }
    return () => {
      users -= 1;
      if (users === 0) {
        window.clearTimeout(timer);
        document.removeEventListener('visibilitychange', onVisibility);
      }
    };
  }, []);
  return useStore();
}
