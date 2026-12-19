/**
 * @file words.ts
 * @description The words and chip colours of subtitle states: a language's state (missing, below the pass mark, ok),
 * a site's state (Key refused, No key needed, Off…), and the time of the next search.
 * Used by: SubtitlesView, SubtitlePanel, SiteChips, Settings › Subtitles.
 */
import type { SubtitleSite, SubtitleState } from '@/api/types';
import { stamp } from '@/lib/format';

/** The reel-chip data-state for a language's state: missing is bad, below the pass mark is a warning. */
export function langChip(state: SubtitleState): 'failed' | 'wanted' | 'available' {
  return state === 'missing' ? 'failed' : state === 'below' ? 'wanted' : 'available';
}

export function langStateWord(state: SubtitleState): string {
  return state === 'missing' ? 'missing' : state === 'below' ? 'below the pass mark' : 'there';
}

const SITE_STATES: Record<SubtitleSite['state'], { label: string; chip: 'available' | 'wanted' | 'failed' | 'muted' }> = {
  off: { label: 'Off', chip: 'muted' },
  no_key: { label: 'No key yet', chip: 'wanted' },
  key_set: { label: 'Key set', chip: 'available' },
  key_refused: { label: 'Key refused', chip: 'failed' },
  no_key_needed: { label: 'No key needed', chip: 'available' },
  not_answering: { label: 'Not answering', chip: 'failed' },
  limit: { label: 'Daily limit reached', chip: 'wanted' },
};

export function siteState(state: SubtitleSite['state']) {
  return SITE_STATES[state];
}

/** "18:00" today, "Tomorrow 06:00", "Wed 19 Nov 06:00", or "" without a time. */
export function whenNext(s: string): string {
  const d = stamp(s);
  if (!d) return '';
  if (d.getTime() <= Date.now()) return 'soon';
  const time = d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });
  const today = new Date();
  const tomorrow = new Date(today.getFullYear(), today.getMonth(), today.getDate() + 1);
  if (d.toDateString() === today.toDateString()) return time;
  if (d.toDateString() === tomorrow.toDateString()) return `tomorrow ${time}`;
  return `${d.toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' })} ${time}`;
}

/** The score's colour: green at or above the pass mark, the warning colour below it. */
export function scoreTone(score: number, pass: number): 'ok' | 'warn' {
  return score >= pass ? 'ok' : 'warn';
}
