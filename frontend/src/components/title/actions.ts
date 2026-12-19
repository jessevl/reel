/**
 * @file actions.ts
 * @description What the parts of a title page can ask the page to do, in one object so each part gets the same
 * rules: actions that answer with the page put it in place at once; errors show the server's sentence as a toast
 * (a 409 says which service to set up, and where); a search started by hand makes the page refresh for a minute.
 * Used by: TitleScreen (makes it), TitleHero, Seasons, EpisodeRow, FilmFiles, NeedsMatch.
 */
import type { FileBrief, TitlePage } from '@/api/types';
import type { ReleaseTarget } from './ReleasePanel';

export interface TitleActions {
  page: TitlePage;
  /** Puts the server's fresh answer in place. */
  setPage: (page: TitlePage) => void;
  reload: () => Promise<void>;
  /** Runs an action; on success shows `done` (when given) and on failure the server's sentence. */
  run: <T>(work: () => Promise<T>, done?: string | ((result: T) => string)) => Promise<T | undefined>;
  /** Opens the release panel. */
  chooseRelease: (target: ReleaseTarget) => void;
  /** Starts an automatic search (the whole title, some episodes or a season). */
  searchNow: (label: string, episodeIds?: string[], season?: number) => void;
  /** Asks before deleting a file (it goes to the library's replaced folder, but Reel no longer sees it). */
  askDeleteFile: (file: FileBrief, label: string) => void;
  /** Opens Report a problem (a series asks which episode, starting at this one or the last one watched). */
  reportProblem: (episodeId?: string) => void;
  /** Opens the subtitle chooser for a file (the page's ?subtitles=<fileId>). */
  fixSubtitles: (fileId: string) => void;
}
