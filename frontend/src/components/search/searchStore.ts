/**
 * @file searchStore.ts
 * @description Whether the search palette is open, and the query it opens with (a redirected /search?q= link, a
 * "search for X" link). Anything in the app that leads to search calls openSearch.
 * Used by: AppShell (draws the palette), useSearchShortcut, the rail, headers, Discover, Tonight, empty states, routes/_app.search.
 */
import { create } from 'zustand';

interface SearchState {
  open: boolean;
  /** The text the palette starts with; empty for a plain open. */
  initial: string;
  show: (initial?: string) => void;
  hide: () => void;
}

export const useSearch = create<SearchState>((set) => ({
  open: false,
  initial: '',
  show: (initial = '') => set({ open: true, initial }),
  hide: () => set({ open: false, initial: '' }),
}));

/** Opens the palette, with a first query when there is one. */
export const openSearch = (initial?: string) => useSearch.getState().show(initial);
