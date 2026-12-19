/**
 * @file itemWords.ts
 * @description How a calendar item describes itself in one line ("S02E05 · The Lake", "Digital release",
 * "In cinemas") and as a full sentence for a compact chip's accessible name and tooltip, so the agenda and the grid say
 * the same thing. Also the small state dot of a grid chip: library states only, coral only for what is on its way.
 * Used by: Agenda, DayGrid.
 */
import type { CalendarItem, State } from '@/api/types';
import { stateWord } from '@/lib/format';

export function itemLine(it: CalendarItem): string {
  if (it.kind === 'film') return it.release === 'cinema' ? 'In cinemas' : 'Digital release';
  return [it.code, it.name].filter(Boolean).join(' · ');
}

export function itemSentence(it: CalendarItem): string {
  return [it.title, itemLine(it), stateWord(it.state)].filter(Boolean).join(' · ');
}

/** A stable key: an episode by its id, a film by its id and which release (a film can be in cinemas and digital). */
export function itemKey(it: CalendarItem): string {
  return it.episode_id ?? `${it.title_id}:${it.release ?? ''}:${it.date}`;
}

export function stateDot(state: State): string {
  switch (state) {
    case 'available':
      return 'var(--reel-ok)';
    case 'wanted':
      return 'var(--reel-warn)';
    case 'downloading':
    case 'queued':
    case 'importing':
      return 'var(--coral)';
    default:
      return 'var(--ink-3)';
  }
}
