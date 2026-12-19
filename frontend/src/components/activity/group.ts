/**
 * @file group.ts
 * @description Folds failed downloads of the same title and episodes into one group, newest first, so Needs you shows
 * one row per thing to decide about instead of one per release that failed.
 * Used by: ActivityScreen.
 */
import type { GrabView } from '@/api/types';

const when = (g: GrabView) => g.finished_at || g.grabbed_at || '';

export function groupFailures(list: GrabView[]): GrabView[][] {
  const groups = new Map<string, GrabView[]>();
  for (const g of [...list].sort((a, b) => when(b).localeCompare(when(a)))) {
    const key = `${g.title_id || g.release_name}|${[...g.episodes].sort().join(',')}`;
    groups.set(key, [...(groups.get(key) ?? []), g]);
  }
  return [...groups.values()];
}
