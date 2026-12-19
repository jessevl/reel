/**
 * @file importFilesModel.ts
 * @description What a file found by Import files is once the person's own choice of title is taken into account,
 * whether it can be adopted, and the words for its status.
 * Used by: ImportFilesSection, ImportFilesParts.
 */
import type { HandCandidate, HandItem, HandStatus, Kind } from '@/api/types';

/** A title chosen by hand for a file, with the episode for a series. */
export interface Choice {
  cand: HandCandidate;
  season: number;
  episode: number;
}

/** What a file is once the person's choice is taken into account. */
export interface Effective {
  cand: HandCandidate | null;
  kind: Kind;
  season: number;
  episode: number;
  status: HandStatus;
  episodeName: string;
}

export function effective(item: HandItem, choice: Choice | undefined): Effective {
  if (choice) {
    const same = choice.cand.tmdb_id === item.match?.tmdb_id && choice.season === item.season && choice.episode === item.episodes[0];
    return {
      cand: choice.cand,
      kind: choice.cand.kind,
      season: choice.season,
      episode: choice.episode,
      status: 'matched',
      episodeName: same ? item.episode_name : '',
    };
  }
  return {
    cand: item.match,
    kind: item.match?.kind ?? item.kind,
    season: item.season,
    episode: item.episodes[0] ?? -1,
    status: item.status,
    episodeName: item.episode_name,
  };
}

/** Whether Reel knows enough to adopt the file. */
export function adoptable(e: Effective): boolean {
  if (!e.cand) return false;
  return e.kind === 'film' || (e.season >= 0 && e.episode > 0);
}

export const STATUS_WORD: Record<HandStatus, string> = {
  matched: 'Matched',
  unsure: 'Unsure',
  not_matched: 'Not matched',
  already_here: 'Already here',
};
