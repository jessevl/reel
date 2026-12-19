/**
 * @file useLoad.ts
 * @description Loading for screens: one hook for a single answer (useLoad) and one for a list that grows a page at a
 * time (usePaged). Both are keyed: a new key drops what belongs to the old one, and an answer that arrives for a key
 * that is no longer current is thrown away (the request is aborted where the API takes a signal). State is only set
 * from the answer, never synchronously in the effect, so a screen renders "loading" from the key alone.
 * Used by: Discover, Preview, Watchlist, List, Series and Films.
 */
import { useCallback, useEffect, useRef, useState } from 'react';

export interface Loaded<T> {
  data: T | undefined;
  error: unknown;
  /** True until the first answer for the key (and while a reload runs). */
  loading: boolean;
  reload: () => void;
  /** Change the data in place (after an action the server confirmed). */
  mutate: (fn: (data: T) => T) => void;
}

interface LoadState<T> {
  key: string | null;
  round: number;
  data?: T;
  error?: unknown;
}

/** Loads `load()` for `key` (null waits). The function may change between renders; the key decides when to load. */
export function useLoad<T>(key: string | null, load: (signal: AbortSignal) => Promise<T>): Loaded<T> {
  const [state, setState] = useState<LoadState<T>>({ key: null, round: -1 });
  const [round, setRound] = useState(0);
  const loadRef = useRef(load);
  useEffect(() => {
    loadRef.current = load;
  });

  useEffect(() => {
    if (key === null) return;
    const ctrl = new AbortController();
    loadRef.current(ctrl.signal).then(
      (data) => {
        if (!ctrl.signal.aborted) setState({ key, round, data });
      },
      (error: unknown) => {
        // A reload that fails keeps what was there and says why.
        if (!ctrl.signal.aborted) setState((s) => ({ key, round, data: s.key === key ? s.data : undefined, error }));
      },
    );
    return () => ctrl.abort();
  }, [key, round]);

  const reload = useCallback(() => setRound((r) => r + 1), []);
  const mutate = useCallback((fn: (data: T) => T) => setState((s) => (s.data === undefined ? s : { ...s, data: fn(s.data) })), []);
  const same = state.key === key;
  return {
    data: same ? state.data : undefined,
    error: same ? state.error : undefined,
    loading: key !== null && (!same || state.round !== round),
    reload,
    mutate,
  };
}

export interface Page<T> {
  items: T[];
  more: boolean;
  total?: number;
}

export interface Paged<T> {
  items: T[];
  total: number | undefined;
  /** The first page has not arrived yet. */
  loading: boolean;
  /** A next page is on its way. */
  busy: boolean;
  hasMore: boolean;
  error: unknown;
  more: () => void;
  reload: () => void;
}

interface PagedState<T> {
  key: string | null;
  round: number;
  items: T[];
  page: number;
  hasMore: boolean;
  total?: number;
  busy: boolean;
  error?: unknown;
}

/**
 * A list read a page at a time (`fetchPage(0)`, `fetchPage(1)`, ...). Items are de-duplicated by `keyOf`, because
 * TMDB's pages shift while you read them and the same title can come twice.
 */
export function usePaged<T>(key: string | null, fetchPage: (page: number) => Promise<Page<T>>, keyOf: (item: T) => string): Paged<T> {
  const [state, setState] = useState<PagedState<T>>({ key: null, round: -1, items: [], page: 0, hasMore: false, busy: false });
  const [round, setRound] = useState(0);
  const fetchRef = useRef(fetchPage);
  const keyOfRef = useRef(keyOf);
  useEffect(() => {
    fetchRef.current = fetchPage;
    keyOfRef.current = keyOf;
  });

  useEffect(() => {
    if (key === null) return;
    let live = true;
    fetchRef.current(0).then(
      (p) => {
        if (live) setState({ key, round, items: dedupe(p.items, keyOfRef.current), page: 0, hasMore: p.more, total: p.total, busy: false });
      },
      (error: unknown) => {
        if (live) setState({ key, round, items: [], page: 0, hasMore: false, busy: false, error });
      },
    );
    return () => {
      live = false;
    };
  }, [key, round]);

  const same = state.key === key && state.round === round;
  const more = useCallback(() => {
    if (!same || state.busy || !state.hasMore) return;
    const next = state.page + 1;
    const at = state.key;
    setState((s) => ({ ...s, busy: true }));
    fetchRef.current(next).then(
      (p) =>
        setState((s) =>
          s.key !== at ? s : { ...s, items: dedupe([...s.items, ...p.items], keyOfRef.current), page: next, hasMore: p.more, total: p.total ?? s.total, busy: false, error: undefined },
        ),
      (error: unknown) => setState((s) => (s.key !== at ? s : { ...s, busy: false, hasMore: false, error })),
    );
  }, [same, state.busy, state.hasMore, state.page, state.key]);

  return {
    items: state.key === key ? state.items : [],
    total: state.key === key ? state.total : undefined,
    loading: key !== null && !same,
    busy: same && state.busy,
    hasMore: same && state.hasMore,
    error: state.key === key ? state.error : undefined,
    more,
    reload: useCallback(() => setRound((r) => r + 1), []),
  };
}

function dedupe<T>(items: T[], keyOf: (item: T) => string): T[] {
  const seen = new Set<string>();
  return items.filter((it) => {
    const k = keyOf(it);
    if (seen.has(k)) return false;
    seen.add(k);
    return true;
  });
}

/** `value`, once it stopped changing for `ms` (the search box waits 300 ms). */
export function useDebounced<T>(value: T, ms: number): T {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const t = window.setTimeout(() => setSettled(value), ms);
    return () => window.clearTimeout(t);
  }, [value, ms]);
  return settled;
}
