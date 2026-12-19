/**
 * @file useActivity.ts
 * @description Keeps Activity (GET /v1/activity) fresh: every 5 s while something is on its way (a meter that moves
 * once in 30 s looks stuck), every 30 s otherwise, and not at all while the tab is hidden (a background tab has no one
 * to show it to, and SABnzbd is asked on every call). Coming back to the tab loads at once.
 *
 * Rules: a failed poll keeps the last answer on screen and reports its sentence as `error` instead of toasting (a toast
 * every 5 s would bury the screen); only the first load without any answer is an error state. A slow answer that
 * arrives after a newer request started is dropped, so an action's refresh is never overwritten by an older poll.
 * Used by: ActivityScreen.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { Activity } from '@/api/types';

const FAST_MS = 5_000;
const SLOW_MS = 30_000;

export interface ActivityState {
  data: Activity | null;
  /** The last poll's failure, '' when it answered. */
  error: string;
  /** Load now (after an action) and restart the clock from there. */
  refresh: () => void;
  /** Change the shown answer at once (an optimistic removal) until the next poll replaces it. */
  patch: (change: (a: Activity) => Activity) => void;
}

export function useActivity(): ActivityState {
  const [data, setData] = useState<Activity | null>(null);
  const [error, setError] = useState('');
  // The effect owns the timer and the request counter; refresh reaches its loader through this ref.
  const loadRef = useRef<() => void>(() => undefined);

  useEffect(() => {
    let alive = true;
    let timer: number | undefined;
    let seq = 0;

    const load = async () => {
      window.clearTimeout(timer);
      const mine = ++seq;
      let delay = SLOW_MS;
      try {
        const answer = await reel.activity();
        if (!alive || mine !== seq) return;
        setData(answer);
        setError('');
        if (answer.active.length > 0) delay = FAST_MS;
      } catch (err) {
        if (!alive || mine !== seq) return;
        setError(messageOf(err));
      }
      if (!document.hidden) timer = window.setTimeout(() => void load(), delay);
    };

    const onVisibility = () => {
      if (document.hidden) window.clearTimeout(timer);
      else void load();
    };

    loadRef.current = () => void load();
    void load();
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      alive = false;
      window.clearTimeout(timer);
      document.removeEventListener('visibilitychange', onVisibility);
      loadRef.current = () => undefined;
    };
  }, []);

  const refresh = useCallback(() => loadRef.current(), []);
  const patch = useCallback((change: (a: Activity) => Activity) => setData((d) => (d ? change(d) : d)), []);
  return { data, error, refresh, patch };
}
