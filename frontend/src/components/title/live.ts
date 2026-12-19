/**
 * @file live.ts
 * @description Data that stays fresh on its own: loads once, then again every `every` ms while the tab is visible and
 * at once when the tab comes back. A slower answer never overwrites a newer one (each load has a number and only the
 * latest may land), and `setData` lets an action put the server's fresh answer in place without waiting for a tick.
 * A failed background refresh keeps the last good data: the error only matters while there is nothing to show.
 * Used by: TitleScreen (10 s while a download runs), TonightScreen (30 s).
 */
import { useCallback, useEffect, useRef, useState } from 'react';

export interface Live<T> {
  data: T | null;
  error: unknown;
  /** Loads again now. Resolves when the answer has landed (or was overtaken). */
  reload: () => Promise<void>;
  /** Puts fresh data in place (the answer of an action) and drops any load still on its way. */
  setData: (data: T) => void;
}

/** `every` may depend on the data (refresh fast only while something moves); null stops the timer. `initial` is shown
 * until the first load lands (a page the caller already has). */
export function useLive<T>(load: () => Promise<T>, every: number | null | ((data: T | null) => number | null), initial: T | null = null): Live<T> {
  const [data, setState] = useState<T | null>(initial);
  const [error, setError] = useState<unknown>(null);
  const loadRef = useRef(load);
  const seq = useRef(0);

  // The latest closure, so callers may pass an inline function without restarting the timers.
  useEffect(() => {
    loadRef.current = load;
  });

  const reload = useCallback(async () => {
    const n = ++seq.current;
    try {
      const next = await loadRef.current();
      if (n !== seq.current) return;
      setState(next);
      setError(null);
    } catch (err) {
      if (n !== seq.current) return;
      setError(err);
    }
  }, []);

  const setData = useCallback((next: T) => {
    seq.current++;
    setState(next);
    setError(null);
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  const ms = typeof every === 'function' ? every(data) : every;

  useEffect(() => {
    const visible = () => document.visibilityState === 'visible';
    const onVisible = () => {
      if (visible()) void reload();
    };
    document.addEventListener('visibilitychange', onVisible);
    const timer = ms ? window.setInterval(onVisible, ms) : undefined;
    return () => {
      document.removeEventListener('visibilitychange', onVisible);
      if (timer !== undefined) window.clearInterval(timer);
    };
  }, [ms, reload]);

  return { data, error, reload, setData };
}
