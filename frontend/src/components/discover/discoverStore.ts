/**
 * @file discoverStore.ts
 * @description Which Discover view is open (For you, a paged list such as Trending or a genre, all of one shelf, the
 * genre picker) and the All / Series / Films switch. Kept in a store rather than the route so coming back from a
 * preview lands on the same view; it lives for the session only.
 * Used by: DiscoverScreen, DiscoverPane.
 */
import { create } from 'zustand';
import type { LineName } from '@frameer/icons';
import type { Kind } from '@/api/types';

export type KindChoice = Kind | 'all';

export type DiscoverView =
  | { id: 'for-you' }
  | { id: 'genres' }
  /** A paged TMDB list (/v1/discover/list/{name}); `kind` pins it to one kind (genres, or a shelf's Show all). */
  | { id: 'list'; name: string; title: string; note?: string; kind?: Kind }
  /** Every poster of one of For you's shelves (they are not paged lists on the server). */
  | { id: 'shelf'; shelfId: string; title: string; note?: string };

/** The fixed lists in the pane and the phone chips, in that order. */
export const LISTS: { name: string; title: string; note: string; line: LineName; only?: Kind }[] = [
  { name: 'trending', title: 'Trending', note: 'Most watched this week on TMDB', line: 'chartline' },
  { name: 'popular', title: 'Popular', note: 'Popular with TMDB visitors from your region', line: 'heart' },
  { name: 'upcoming', title: 'Coming soon', note: 'First episodes and releases on their way', line: 'upcoming' },
  { name: 'on_the_air', title: 'On the air', note: 'Series with new episodes this week', line: 'live', only: 'series' },
  { name: 'top_rated', title: 'Top rated', note: "By TMDB's voters", line: 'star' },
];

/** The server's shelf ids that have a paged list behind them (Show all opens it). */
export const SHELF_LISTS: Record<string, { name: string; kind: Kind }> = {
  'trending-series': { name: 'trending', kind: 'series' },
  'trending-films': { name: 'trending', kind: 'film' },
  'popular-series': { name: 'popular', kind: 'series' },
  'popular-films': { name: 'popular', kind: 'film' },
  'coming-films': { name: 'upcoming', kind: 'film' },
  'new-series': { name: 'upcoming', kind: 'series' },
  'top-series': { name: 'top_rated', kind: 'series' },
  'top-films': { name: 'top_rated', kind: 'film' },
};

interface DiscoverState {
  view: DiscoverView;
  kind: KindChoice;
  setView: (view: DiscoverView) => void;
  setKind: (kind: KindChoice) => void;
}

export const useDiscover = create<DiscoverState>((set) => ({
  view: { id: 'for-you' },
  kind: 'all',
  setView: (view) => set({ view }),
  // Choosing a kind un-pins a list that a shelf pinned to one kind (a genre stays: its id belongs to one kind).
  setKind: (kind) =>
    set((s) => ({ kind, view: s.view.id === 'list' && s.view.kind && !s.view.name.startsWith('genre-') ? { ...s.view, kind: undefined } : s.view })),
}));

export function viewTitle(view: DiscoverView): string {
  switch (view.id) {
    case 'for-you':
      return 'For you';
    case 'genres':
      return 'Genres';
    default:
      return view.title;
  }
}

/** The pane row a view belongs to (a genre list under Genres, a provider under its own row). */
export function paneId(view: DiscoverView): string {
  if (view.id === 'list') return view.name.startsWith('genre-') ? 'genres' : `list:${view.name}`;
  if (view.id === 'shelf') return 'for-you';
  return view.id;
}
