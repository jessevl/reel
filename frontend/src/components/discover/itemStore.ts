/**
 * @file itemStore.ts
 * @description What changed about a TMDB title since its list was loaded, and where it streams.
 *
 * Patches: an Add, a watchlist change or "Not interested" patches the title by its key, so every poster of that title
 * (it can sit on three shelves at once) shows the new state without reloading the shelves. A screen that loads fresh
 * data from the server calls resetPatches(): the server's answer is newer than any patch.
 *
 * Where to watch: posters without a library state ask which of the household's services carry them. Keys asked by
 * all posters in one render are gathered and sent in batches of at most 60 (the server's limit), one batch after the
 * other, each key once per session. A 409 (TMDB not set up) stops asking: the screen already says so.
 * Used by: DiscoverPoster, actions, the Discover, Preview, Search palette, Watchlist and List screens.
 */
import { useEffect } from 'react';
import { create } from 'zustand';
import { reel } from '@/api/reel';
import { ApiError } from '@/api/client';
import type { DiscoverItem, LibraryState, Provider } from '@/api/types';
import { itemKey } from './kit';

export interface ItemPatch {
  library?: LibraryState | null;
  watchlist?: boolean;
  dismissed?: boolean;
  /** An action on the title is on its way: its buttons wait. */
  busy?: boolean;
}

interface ItemsState {
  patches: Record<string, ItemPatch>;
  where: Record<string, Provider[]>;
  /** The household chose to hide titles its services carry (Settings › Discover). */
  hide: boolean;
  patch: (key: string, p: ItemPatch) => void;
  resetPatches: () => void;
}

export const useItems = create<ItemsState>((set) => ({
  patches: {},
  where: {},
  hide: false,
  patch: (key, p) => set((s) => ({ patches: { ...s.patches, [key]: { ...s.patches[key], ...p } } })),
  resetPatches: () => set({ patches: {} }),
}));

export const patchItem = (key: string, p: ItemPatch) => useItems.getState().patch(key, p);
export const resetPatches = () => useItems.getState().resetPatches();

/** A title as it stands now: the loaded item with its patch applied. */
export interface ItemView {
  library: LibraryState | null;
  watchlist: boolean;
  dismissed: boolean;
  busy: boolean;
  where: Provider[] | undefined;
  /** Hidden because a service the household pays for carries it (and it is not in the library). */
  hiddenByService: boolean;
}

export function useItemView(item: Pick<DiscoverItem, 'kind' | 'tmdb_id' | 'library' | 'watchlist'>): ItemView {
  const key = itemKey(item);
  const p = useItems((s) => s.patches[key]);
  const where = useItems((s) => s.where[key]);
  const hide = useItems((s) => s.hide);
  const library = p?.library !== undefined ? p.library : item.library;
  return {
    library,
    watchlist: p?.watchlist ?? item.watchlist,
    dismissed: p?.dismissed ?? false,
    busy: p?.busy ?? false,
    where,
    hiddenByService: hide && !library && !!where && where.length > 0,
  };
}

const asked = new Set<string>();
let queue: string[] = [];
let timer: number | undefined;
let running = false;
let off = false;

/** Ask where these titles stream (only the ones not asked before). */
export function askWhere(keys: string[]) {
  if (off) return;
  for (const k of keys) {
    if (!asked.has(k)) {
      asked.add(k);
      queue.push(k);
    }
  }
  if (queue.length && timer === undefined) timer = window.setTimeout(flush, 0);
}

async function flush() {
  timer = undefined;
  if (running) return;
  running = true;
  try {
    while (queue.length && !off) {
      const batch = queue.slice(0, 60);
      queue = queue.slice(60);
      try {
        const res = await reel.where(batch);
        const found: Record<string, Provider[]> = {};
        for (const k of batch) found[k] = res.where[k] ?? [];
        useItems.setState((s) => ({ where: { ...s.where, ...found }, hide: res.hide }));
      } catch (err) {
        if (err instanceof ApiError && err.status === 409) off = true;
        // Otherwise these keys stay unknown: a poster simply shows no service.
      }
    }
  } finally {
    running = false;
  }
}

/** After rendering items, ask where the ones outside the library stream. */
export function useWhere(items: readonly Pick<DiscoverItem, 'kind' | 'tmdb_id' | 'library'>[] | undefined) {
  const keys = (items ?? []).filter((it) => !it.library).map(itemKey).join(',');
  useEffect(() => {
    if (keys) askWhere(keys.split(','));
  }, [keys]);
}
