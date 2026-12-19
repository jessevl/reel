/**
 * @file playing.ts
 * @description Starting playback from anywhere: the player's address (`/play/<file>?episode=<id>`), a navigate function
 * for it, and which episode or file the Play button of a title means (resume what is half watched, else the next unwatched episode with a file).
 * The address is built as a string because the player route reads `?episode=` itself; once it validates its search,
 * this can become a typed `navigate({ to: '/play/$fileId', search })`.
 * Used by: PlayLink, TitleHero, Seasons, EpisodeRow.
 */
import { useNavigate } from '@tanstack/react-router';
import type { EpisodeView, FileBrief, TitlePage } from '@/api/types';
import { shortCode } from '@/lib/format';
import { timeLeft } from './words';

export function playHref(fileId: string, episodeId?: string): string {
  const base = `/play/${encodeURIComponent(fileId)}`;
  return episodeId ? `${base}?episode=${encodeURIComponent(episodeId)}` : base;
}

/** Opens the player inside the app (menus and keys; links use PlayLink). */
export function usePlay(): (fileId: string, episodeId?: string) => void {
  const navigate = useNavigate();
  return (fileId, episodeId) => void navigate({ href: playHref(fileId, episodeId) });
}

export interface PlayTarget {
  fileId: string;
  episode: EpisodeView | null;
  /** "Resume S2 E7", "Play S4 E3", "Play". */
  label: string;
  /** "31 min left" when resuming. */
  note: string;
}

const partly = (position: number, duration: number, watched: boolean) => !watched && position > 0 && duration > 0;

/** The regular episodes in watching order (specials are left out: they are not "next"). */
export function watchOrder(page: TitlePage): EpisodeView[] {
  return page.seasons
    .filter((s) => s.number > 0)
    .sort((a, b) => a.number - b.number)
    .flatMap((s) => [...s.episodes].sort((a, b) => a.number - b.number));
}

/** What Play means on this title, or null when nothing can be played. */
export function playTarget(page: TitlePage): PlayTarget | null {
  if (page.title.kind === 'film') {
    const file: FileBrief | undefined = page.files[0];
    if (!file) return null;
    if (partly(page.position, page.duration, page.watched)) {
      return { fileId: file.id, episode: null, label: 'Resume', note: timeLeft(page.position, page.duration) };
    }
    return { fileId: file.id, episode: null, label: 'Play', note: '' };
  }
  const order = watchOrder(page);
  const withFile = order.filter((e) => e.file_id);
  if (withFile.length === 0) return null;
  const target = (e: EpisodeView, verb: string): PlayTarget => ({
    fileId: e.file_id,
    episode: e,
    label: `${verb} ${shortCode(e.season, e.number)}`,
    note: verb === 'Resume' ? timeLeft(e.position, e.duration) : '',
  });
  // Half watched wins: the furthest one along the series is the one being watched now.
  const resume = [...withFile].reverse().find((e) => partly(e.position, e.duration, e.watched));
  if (resume) return target(resume, 'Resume');
  // Else the first unwatched episode with a file after the last one watched; else from the start.
  let lastWatched = -1;
  order.forEach((e, i) => {
    if (e.watched) lastWatched = i;
  });
  const next = order.slice(lastWatched + 1).find((e) => e.file_id && !e.watched) ?? withFile.find((e) => !e.watched);
  if (next) return target(next, 'Play');
  return target(withFile[0], 'Play');
}
