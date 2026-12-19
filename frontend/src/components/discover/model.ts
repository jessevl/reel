/**
 * @file model.ts
 * @description Words Discover derives from a title: the chip a poster shows (library state, else the household's
 * service, else "In watchlist"), the line under a poster ("Series · 2023 · 8.1"), and when a film not out yet will be
 * looked for.
 * Used by: DiscoverPoster, AddPanel, OutsideTitle.
 */
import type { DiscoverItem, Preview } from '@/api/types';
import { day } from '@/lib/format';
import type { ItemView } from './itemStore';
import { kindWord } from './kit';

export function chipOf(view: ItemView): { state?: NonNullable<ItemView['library']>['state']; progress?: number; label?: string } {
  if (view.library) return { state: view.library.state, progress: view.library.progress };
  if (view.where && view.where.length > 0) return { label: `On ${view.where[0].name}` };
  if (view.watchlist) return { label: 'In watchlist' };
  return {};
}

export function subOf(item: Pick<DiscoverItem, 'kind' | 'year' | 'rating'>): string {
  const parts = [kindWord(item.kind)];
  if (item.year) parts.push(String(item.year));
  if (item.rating > 0) parts.push(item.rating.toFixed(1));
  return parts.join(' · ');
}

const today = () => new Date().toISOString().slice(0, 10);

/** For a film not out yet: the sentence about when Reel starts looking. */
export function releaseNote(p: Preview): string | null {
  if (p.kind !== 'film') return null;
  if (p.digital_release && p.digital_release > today()) return `Out digitally on ${day(p.digital_release)}. Reel waits for that, then searches.`;
  if (!p.digital_release && p.date && p.date > today()) return `In cinemas from ${day(p.date)}. Reel searches once it is out digitally.`;
  return null;
}

