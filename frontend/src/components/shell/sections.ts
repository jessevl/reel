/**
 * @file sections.ts
 * @description Reel's sections, in rail order, with their routes and line icons; and which one a path belongs to.
 * Used by: AppShell (rail and tab bar).
 */
import type { LineName } from '@frameer/icons';

export interface Section {
  id: 'tonight' | 'discover' | 'series' | 'films' | 'calendar' | 'activity' | 'settings';
  label: string;
  to: string;
  line: LineName;
}

export const SECTIONS: Section[] = [
  { id: 'tonight', label: 'Tonight', to: '/', line: 'moon' },
  { id: 'discover', label: 'Discover', to: '/discover', line: 'sparkle' },
  { id: 'series', label: 'Series', to: '/series', line: 'monitor' },
  { id: 'films', label: 'Films', to: '/films', line: 'film' },
  { id: 'calendar', label: 'Calendar', to: '/calendar', line: 'upcoming' },
  { id: 'activity', label: 'Activity', to: '/activity', line: 'download' },
];

export const SETTINGS: Section = { id: 'settings', label: 'Settings', to: '/settings', line: 'settings' };

/** The section a path belongs to (title pages count under Series or Films by their kind, which the page knows). */
export function sectionOf(path: string): Section['id'] | null {
  if (path === '/' || path === '') return 'tonight';
  for (const s of [...SECTIONS, SETTINGS]) {
    if (s.to !== '/' && (path === s.to || path.startsWith(`${s.to}/`))) return s.id;
  }
  if (path.startsWith('/preview/') || path.startsWith('/lists/') || path.startsWith('/watchlist')) return 'discover';
  return null;
}

/** The sections with a pane (the first column of the stage card): Discover's ways in and Settings' sections. */
export function hasPane(section: Section['id'] | null): boolean {
  return section === 'settings' || section === 'discover';
}
