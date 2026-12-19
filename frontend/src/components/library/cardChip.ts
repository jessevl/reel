/**
 * @file cardChip.ts
 * @description The chip on a library poster, from its card: a title that needs a match says so first (nothing else
 * about it is reliable), then a running download with its percentage, then a series' missing episodes ("3 missing"),
 * else the title's state (Available, Coming, Not followed, Wanted).
 * Used by: library/LibraryScreen, search/SearchPalette.
 */
import type { Card, State } from '@/api/types';
import { plural } from '@/components/discover/kit';

export function cardChip(c: Card): { state: State; progress?: number; label?: string } {
  if (c.match === 'needs_match') return { state: 'wanted', label: 'Needs a match' };
  if (c.active > 0 || c.state === 'downloading') return { state: 'downloading', progress: c.progress };
  if (c.kind === 'series' && c.missing > 0) return { state: 'wanted', label: `${plural(c.missing, 'missing', 'missing')}` };
  return { state: c.state };
}
