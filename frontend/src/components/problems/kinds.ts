/**
 * @file kinds.ts
 * @description The words of a problem report, in one place: the four kinds a person picks from (Picture, Sound,
 * Subtitles, Won’t play; Other is the text box) with their short lists, what "Then" defaults to for each, the three
 * choices of "Then", and the links into the subtitle tools. Rules: the ids match the server's (internal/problems
 * Kinds); sound, picture and won’t-play default to finding another release, subtitles to fixing the subtitles.
 * The subtitle tools are stream D's: the title page opens its subtitle chooser with `?subtitles=<fileId>`, the player
 * opens its timing popover with `?timing=1`; this file only builds those addresses.
 * Also how a problem names what it is about ("Severance · S2 E7").
 * Used by: ReportForm, ProblemsView, the player's report sheet.
 */
import type { LineName } from '@frameer/icons';
import type { Problem, ProblemAction, ProblemKind } from '@/api/types';
import { playHref } from '@/components/title/playing';
import { shortCode } from '@/lib/format';
import '@/components/player/icons';

export interface KindDef {
  id: Exclude<ProblemKind, 'other'>;
  label: string;
  hint: string;
  icon: LineName;
  details: { id: string; label: string }[];
}

export const KINDS: KindDef[] = [
  { id: 'picture', label: 'Picture', hint: 'Blocky, wrong shape', icon: 'monitor', details: [{ id: 'blocky', label: 'Blocky' }, { id: 'wrong_shape', label: 'Wrong shape' }] },
  {
    id: 'sound',
    label: 'Sound',
    hint: 'Language, sync, silence',
    icon: 'sound',
    details: [
      { id: 'wrong_language', label: 'Wrong language' },
      { id: 'out_of_sync', label: 'Out of sync' },
      { id: 'no_sound', label: 'No sound' },
      { id: 'too_quiet', label: 'Too quiet' },
    ],
  },
  {
    id: 'subtitles',
    label: 'Subtitles',
    hint: 'Missing, wrong, off',
    icon: 'captions',
    details: [
      { id: 'missing', label: 'Missing' },
      { id: 'wrong', label: 'Wrong ones' },
      { id: 'off', label: 'Out of sync' },
    ],
  },
  { id: 'playback', label: 'Won’t play', hint: 'Stops or never starts', icon: 'warning', details: [{ id: 'stops', label: 'Stops partway' }, { id: 'wont_start', label: 'Never starts' }] },
];

/** What "Then" starts as for a kind. */
export function defaultAction(kind: ProblemKind | null): ProblemAction {
  if (kind === 'subtitles') return 'subtitles';
  if (kind === 'picture' || kind === 'sound' || kind === 'playback') return 'replace';
  return 'tell';
}

export const ACTIONS: Record<ProblemAction, { label: string; sub: string }> = {
  replace: { label: 'Turn this release down and find another', sub: 'It goes on the blocklist; you keep watching this one until the new one is in.' },
  subtitles: { label: 'Fix the subtitles', sub: 'Choose another subtitle or fix its timing. The problem closes once a fix is saved.' },
  tell: { label: 'Only tell the household', sub: 'It shows in Activity › Problems.' },
};

/** The title page with its subtitle chooser open for a file (stream D builds the chooser). */
export function chooseSubtitleHref(titleId: string, fileId: string): string {
  return `/title/${encodeURIComponent(titleId)}?subtitles=${encodeURIComponent(fileId)}`;
}

/** The player with its subtitle timing popover open (stream D builds the popover). */
export function timingHref(fileId: string, episodeId?: string): string {
  const base = playHref(fileId, episodeId);
  return `${base}${base.includes('?') ? '&' : '?'}timing=1`;
}

/** "Severance · S2 E7", or the film's title. */
export function problemName(p: Problem): string {
  const name = p.title || p.release_name;
  return p.episode_id && p.season + p.number > 0 ? `${name} · ${shortCode(p.season, p.number)}` : name;
}
