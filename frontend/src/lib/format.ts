/**
 * @file format.ts
 * @description Small formatting rules the screens share: sizes, durations, dates ("Wed 19 Nov", "in 3 days"),
 * episode codes and state words.
 * Used by: every screen.
 */
import type { State } from '@/api/types';

export function bytes(n: number): string {
  if (!n) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v >= 100 || i === 0 ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

export function minutes(seconds: number): string {
  const m = Math.max(1, Math.round(seconds / 60));
  if (m < 60) return `${m} min`;
  return `${Math.floor(m / 60)} h ${m % 60} min`;
}

export function clock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const mm = h > 0 ? String(m).padStart(2, '0') : String(m);
  return `${h > 0 ? `${h}:` : ''}${mm}:${String(sec).padStart(2, '0')}`;
}

const DAY = 24 * 60 * 60 * 1000;

/** "2026-11-19" → "Wed 19 Nov" (with the year when not this year). */
export function day(date: string): string {
  if (!date) return '';
  const d = new Date(`${date.slice(0, 10)}T12:00:00`);
  if (Number.isNaN(d.getTime())) return date;
  const opts: Intl.DateTimeFormatOptions = { weekday: 'short', day: 'numeric', month: 'short' };
  if (d.getFullYear() !== new Date().getFullYear()) opts.year = 'numeric';
  return d.toLocaleDateString('en-GB', opts);
}

/** "Today", "Tomorrow", "Yesterday", "in 3 days", "3 days ago", or the date. */
export function relativeDay(date: string): string {
  if (!date) return '';
  const d = new Date(`${date.slice(0, 10)}T12:00:00`);
  const today = new Date();
  today.setHours(12, 0, 0, 0);
  const diff = Math.round((d.getTime() - today.getTime()) / DAY);
  if (diff === 0) return 'Today';
  if (diff === 1) return 'Tomorrow';
  if (diff === -1) return 'Yesterday';
  if (diff > 1 && diff < 7) return `in ${diff} days`;
  if (diff < -1 && diff > -7) return `${-diff} days ago`;
  return day(date);
}

/** A server timestamp ("2026-11-14 18:42:00", UTC) as a local Date. */
export function stamp(s: string): Date | null {
  if (!s) return null;
  const d = new Date(`${s.replace(' ', 'T')}Z`);
  return Number.isNaN(d.getTime()) ? null : d;
}

export function ago(s: string): string {
  const d = stamp(s);
  if (!d) return '';
  const mins = Math.round((Date.now() - d.getTime()) / 60000);
  if (mins < 1) return 'just now';
  if (mins < 60) return `${mins} min ago`;
  const h = Math.round(mins / 60);
  if (h < 24) return `${h} h ago`;
  return relativeDay(d.toISOString().slice(0, 10));
}

export function shortCode(season: number, episode: number): string {
  return `S${season} E${episode}`;
}

const WORDS: Record<State, string> = {
  available: 'Available',
  importing: 'Importing',
  downloading: 'Downloading',
  queued: 'Queued',
  wanted: 'Wanted',
  airs: 'Coming',
  skipped: 'Not followed',
};

export function stateWord(state: State, progress?: number): string {
  if (state === 'downloading' && progress && progress > 0 && progress < 100) return `${Math.round(progress)}%`;
  return WORDS[state] ?? state;
}

export function eta(seconds: number): string {
  if (!seconds || seconds < 0) return '';
  if (seconds < 60) return 'under a minute';
  return minutes(seconds);
}
