/**
 * @file words.ts
 * @description The small sentences of the title page and Tonight that lib/format does not have: a release's age, a
 * season's name, a grab's progress line, an episode's second line and the hero's meta line. Plain words, sentence
 * case, no exclamation marks.
 * Used by: TitleHero, Seasons, EpisodeRow, ReleasePanel, Grabs, TonightScreen.
 */
import type { ActiveGrab, EpisodeView, SeasonView, Title } from '@/api/types';
import { bytes, day, eta, minutes, relativeDay } from '@/lib/format';

/** A release's age from hours: "41 min", "5 h", "3 days", "2 years". */
export function age(hours: number): string {
  if (!Number.isFinite(hours) || hours < 0) return '';
  if (hours < 1) return `${Math.max(1, Math.round(hours * 60))} min`;
  if (hours < 48) return `${Math.round(hours)} h`;
  const days = Math.round(hours / 24);
  if (days < 365) return `${days} days`;
  const years = Math.round(days / 365);
  return years === 1 ? '1 year' : `${years} years`;
}

export function seasonName(s: Pick<SeasonView, 'number' | 'name'>): string {
  if (s.number === 0) return 'Specials';
  return `Season ${s.number}`;
}

/** "Downloading 41% · 2.4 GB · 3 min left", "Queued · 2.4 GB", "Importing". */
export function grabLine(g: ActiveGrab): string {
  const parts: string[] = [];
  if (g.state === 'downloading') parts.push(g.progress > 0 ? `Downloading ${Math.round(g.progress)}%` : 'Downloading');
  else if (g.state === 'queued') parts.push('Queued in SABnzbd');
  else parts.push('Importing into the library');
  if (g.size > 0 && g.state !== 'importing') parts.push(bytes(g.size));
  const left = g.state === 'downloading' ? eta(g.eta_seconds) : '';
  if (left) parts.push(`${left} left`);
  return parts.join(' · ');
}

/** True when the date (YYYY-MM-DD) is after today. */
export function isFuture(date: string): boolean {
  if (!date) return false;
  const today = new Date();
  const local = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}-${String(today.getDate()).padStart(2, '0')}`;
  return date.slice(0, 10) > local;
}

/** An episode's second line: what is on disk, what is coming, or what is missing. */
export function episodeLine(e: EpisodeView): string {
  if (e.grab) return grabLine(e.grab);
  if (e.file) {
    const parts = [e.file.summary || e.file.quality, bytes(e.file.size)].filter(Boolean);
    const subs = subtitleLanguages(e.file.subtitles.map((s) => s.language), e.file.embedded_subtitles);
    if (subs) parts.push(`${subs} subtitles`);
    return parts.join(' · ');
  }
  if (!e.air_date) return 'No air date yet';
  if (isFuture(e.air_date)) {
    const rel = relativeDay(e.air_date);
    return rel === day(e.air_date) ? `Airs ${rel}` : `Airs ${rel.toLowerCase()} · ${day(e.air_date)}`;
  }
  const aired = `Aired ${day(e.air_date)}`;
  if (e.state === 'skipped') return `${aired} · not followed`;
  if (e.state === 'wanted') return `${aired} · not found yet`;
  return aired;
}

/** "NL, EN": the distinct languages, upper case, sidecars first. */
export function subtitleLanguages(sidecars: string[], embedded: string[] | null): string {
  const seen = new Set<string>();
  for (const l of [...sidecars, ...(embedded ?? [])]) {
    const code = l.trim().toUpperCase();
    if (code) seen.add(code);
  }
  return [...seen].join(', ');
}

/** The hero's line: "2022– · Apple TV+ · Thriller, Drama · 16 · 50 min · 8.1". */
export function heroMeta(t: Title, seasons: number): string[] {
  const parts: string[] = [];
  if (t.kind === 'series') {
    const ended = t.status === 'Ended' || t.status === 'Canceled';
    const lastYear = t.last_air ? t.last_air.slice(0, 4) : '';
    if (t.year) parts.push(ended && lastYear && lastYear !== String(t.year) ? `${t.year}–${lastYear}` : ended ? String(t.year) : `${t.year}–`);
    if (t.networks?.length) parts.push(t.networks.slice(0, 2).join(', '));
    if (seasons > 0) parts.push(seasons === 1 ? '1 season' : `${seasons} seasons`);
  } else if (t.year) {
    parts.push(String(t.year));
  }
  if (t.genres?.length) parts.push(t.genres.slice(0, 3).join(', '));
  if (t.certification) parts.push(t.certification);
  if (t.runtime > 0) parts.push(minutes(t.runtime * 60));
  if (t.rating > 0) parts.push(`★ ${t.rating.toFixed(1)}`);
  return parts;
}

/** "31 min left" from seconds watched and the length. */
export function timeLeft(position: number, duration: number): string {
  return `${minutes(Math.max(0, duration - position))} left`;
}
