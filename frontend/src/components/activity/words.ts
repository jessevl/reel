/**
 * @file words.ts
 * @description The small wording rules of Activity, kept apart from the rows so they read the same everywhere: how a
 * grab names what it brings ("The Bear · S04E01, S04E02", a season pack as a range), which line icon a history event
 * gets, and the day headings of the history feed ("Today", "Yesterday", "Wed 12 Nov") in the viewer's time zone.
 * Used by: GrabRows, HistoryFeed, BlocklistView, ActivityScreen.
 */
import type { LineName } from '@frameer/icons';
import type { GrabView } from '@/api/types';
import { day, stamp } from '@/lib/format';

/** Episode codes as one short phrase: up to three listed, more as "first–last" (a season pack lists ten or more). */
export function episodesLabel(codes: string[]): string {
  if (codes.length === 0) return '';
  if (codes.length <= 3) return codes.join(', ');
  return `${codes[0]}–${codes[codes.length - 1]}`;
}

/** "The Bear · S04E01" — the title and what of it the grab brings. A title removed since keeps its release name. */
export function grabName(g: GrabView): string {
  const name = g.title || g.release_name;
  const eps = episodesLabel(g.episodes);
  return eps ? `${name} · ${eps}` : name;
}

/** The line icon for a history event kind; unknown kinds get the plain activity mark. */
export function eventIcon(kind: string): LineName {
  switch (kind) {
    case 'grabbed':
      return 'download';
    case 'imported':
      return 'checkcircle';
    case 'upgraded':
      return 'arrowup';
    case 'failed':
      return 'warning';
    case 'removed':
      return 'close';
    case 'deleted':
      return 'trash';
    case 'missing':
      return 'searchx';
    case 'subtitles':
      return 'text';
    case 'added':
      return 'plus';
    default:
      return 'activity';
  }
}

/** A Date's local calendar day ("2026-11-14"). */
export function dayKey(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/** The local calendar day of a server timestamp, the key the feed groups by. */
export function localDay(at: string): string {
  const d = stamp(at);
  return d ? dayKey(d) : '';
}

/** A history day heading: "Today", "Yesterday", else the date ("Wed 12 Nov"). */
export function dayHeading(key: string, today: string, yesterday: string): string {
  if (key === today) return 'Today';
  if (key === yesterday) return 'Yesterday';
  return day(key);
}

/** The local time of a server timestamp ("18:42"). */
export function clockTime(at: string): string {
  const d = stamp(at);
  return d ? d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' }) : '';
}

/** The full local date and time, for a title attribute. */
export function fullTime(at: string): string {
  const d = stamp(at);
  return d ? d.toLocaleString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' }) : '';
}
