/**
 * @file store.ts
 * @description The data side of Settings: the server's settings (one cached copy, so moving between sections does not
 * reload them), typed readers for its nested answer, the save status a section reports to its page, and a small
 * loader for the lists the sections show (people, indexers, profiles ...), and a number saved a moment after its last
 * change (the kit's steppers).
 * Rules: settings are read nested (`{tmdb: {api_key}}`) and written flat (`{"tmdb.api_key": "..."}`); the answer to a
 * write is the whole nested object again and replaces the copy. A secret reads back as the mask when it is set: it is
 * shown as "Set" and never sent back. A failed save keeps the old copy and says why in a toast.
 * Used by: every settings section and SettingsScreen (the status).
 */
import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { create } from 'zustand';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { Settings } from '@/api/types';
import { useAuth } from '@/stores/auth';
import { toast } from '@/stores/toast';
import type { SaveState } from '@frameer/components/ui';

interface SettingsState {
  data: Settings | null;
  error: string | null;
  loading: boolean;
  load: (force?: boolean) => Promise<void>;
  /** Writes flat keys; throws the server's error so the caller can report it. */
  save: (values: Record<string, unknown>) => Promise<void>;
}

export const useSettingsStore = create<SettingsState>((set, get) => ({
  data: null,
  error: null,
  loading: false,
  load: async (force = false) => {
    if (get().loading || (get().data && !force)) return;
    set({ loading: true });
    try {
      set({ data: await reel.settings(), error: null, loading: false });
    } catch (err) {
      set({ error: messageOf(err), loading: false });
    }
  },
  save: async (values) => {
    const next = await reel.saveSettings(values);
    set({ data: next, error: null });
  },
}));

// The copy belongs to whoever was signed in: another person signing in on this device reads their own.
useAuth.subscribe((s, prev) => {
  if (s.me?.person.id !== prev.me?.person.id) useSettingsStore.setState({ data: null, error: null });
});

/** The value at a dot path of the nested settings ("tmdb.api_key"). */
export function readPath(data: Settings | null, key: string): unknown {
  let cur: unknown = data;
  for (const part of key.split('.')) {
    if (cur === null || typeof cur !== 'object') return undefined;
    cur = (cur as Record<string, unknown>)[part];
  }
  return cur;
}

/** Typed readers over one settings object, each with the default the server seeds. */
export function readers(data: Settings | null) {
  return {
    str: (key: string, def = ''): string => {
      const v = readPath(data, key);
      return typeof v === 'string' ? v : def;
    },
    num: (key: string, def: number): number => {
      const v = readPath(data, key);
      return typeof v === 'number' && Number.isFinite(v) ? v : def;
    },
    bool: (key: string, def: boolean): boolean => {
      const v = readPath(data, key);
      return typeof v === 'boolean' ? v : def;
    },
    strings: (key: string, def: string[] = []): string[] => {
      const v = readPath(data, key);
      return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : def;
    },
    nums: (key: string): number[] => {
      const v = readPath(data, key);
      return Array.isArray(v) ? v.filter((x): x is number => typeof x === 'number') : [];
    },
    /** Whether a secret is set: the server answers the mask (or, never, the clear value) when it is. */
    isSet: (key: string): boolean => {
      const v = readPath(data, key);
      return typeof v === 'string' && v !== '';
    },
  };
}

/** Where a section reports its saves; SettingsScreen draws it in the bar (desktop) or the header (phone). */
export const SaveReport = createContext<(state: SaveState) => void>(() => undefined);

/**
 * Runs a write and reports it: "Saving", then "Saved" (which fades), or "Could not save" with the server's sentence
 * as a toast. Returns the write's answer, or undefined when it failed, so callers need no try of their own.
 */
export function useSaving() {
  const report = useContext(SaveReport);
  return useCallback(
    async <T>(work: () => Promise<T>): Promise<T | undefined> => {
      report('saving');
      try {
        const out = await work();
        report('saved');
        return out;
      } catch (err) {
        report('failed');
        toast.error(messageOf(err));
        return undefined;
      }
    },
    [report],
  );
}

/**
 * Runs a write for typed text (the kit's TextRow) and reports it like useSaving, but a failure is thrown on with the
 * server's sentence, so the row stays open and says it under the field instead of in a toast.
 */
export function useSavingText() {
  const report = useContext(SaveReport);
  return useCallback(
    async (work: () => Promise<unknown>): Promise<void> => {
      report('saving');
      try {
        await work();
        report('saved');
      } catch (err) {
        report('failed');
        throw new Error(messageOf(err), { cause: err });
      }
    },
    [report],
  );
}

/**
 * The system settings with a reporting save: `save({"tmdb.language": "nl-NL"})` (a failure is a toast), and
 * `saveText`, the same for a kit TextRow (a failure is thrown to the row). Loads them on first use.
 */
export function useSystemSettings() {
  const { data, error, load, save } = useSettingsStore();
  const saving = useSaving();
  const savingText = useSavingText();
  useEffect(() => {
    void load();
  }, [load]);
  const put = useCallback((values: Record<string, unknown>) => saving(() => save(values)), [saving, save]);
  const putText = useCallback((values: Record<string, unknown>) => savingText(() => save(values)), [savingText, save]);
  return { data, error, read: readers(data), save: put, saveText: putText, reload: () => load(true) };
}

/**
 * A number saved a moment after the last change (a stepper clicked five times, or a number typed digit by digit, is one
 * save). Shows the new number at once; the server's copy replaces it once saved.
 */
export function useDebouncedNumber(value: number, commit: (value: number) => void, ms = 500): [number, (value: number) => void] {
  const [shown, setShown] = useState<{ value: number; from: number } | null>(null);
  const timer = useRef<number | undefined>(undefined);
  const latest = useRef(commit);
  useEffect(() => {
    latest.current = commit;
  });
  useEffect(() => () => window.clearTimeout(timer.current), []);
  const set = useCallback(
    (next: number) => {
      setShown({ value: next, from: value });
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => latest.current(next), ms);
    },
    [value, ms],
  );
  // A draft from before the server's value changed (the save landed, or another change) gives way to it.
  return [shown && shown.from === value ? shown.value : value, set];
}

interface Loaded<T> {
  data: T | null;
  error: string | null;
  loading: boolean;
}

/**
 * Loads one list from the API and keeps it: `reload()` fetches again, `setData` puts in what a write answered.
 * `fetcher` must be stable (a `reel.*` call or a useCallback): it is the effect's dependency.
 */
export function useLoad<T>(fetcher: () => Promise<T>) {
  const [state, setState] = useState<Loaded<T>>({ data: null, error: null, loading: true });
  const [tick, setTick] = useState(0);
  useEffect(() => {
    let live = true;
    fetcher().then(
      (data) => live && setState({ data, error: null, loading: false }),
      (err: unknown) => live && setState((s) => ({ data: s.data, error: messageOf(err), loading: false })),
    );
    return () => {
      live = false;
    };
  }, [fetcher, tick]);
  const reload = useCallback(() => setTick((t) => t + 1), []);
  const setData = useCallback((data: T) => setState({ data, error: null, loading: false }), []);
  return { ...state, reload, setData };
}

/**
 * Calls `fetcher` every `ms` while `active`, handing each answer to `onData` (a scan or an import running on the
 * server). Errors are skipped: the next tick tries again.
 */
export function usePoll<T>(active: boolean, fetcher: () => Promise<T>, onData: (data: T) => void, ms = 2000) {
  useEffect(() => {
    if (!active) return;
    let live = true;
    const id = window.setInterval(() => {
      fetcher().then(
        (d) => live && onData(d),
        () => undefined,
      );
    }, ms);
    return () => {
      live = false;
      window.clearInterval(id);
    };
  }, [active, fetcher, onData, ms]);
}
