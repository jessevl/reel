/**
 * @file reel.ts
 * @description Every /v1 call the app makes, typed. Screens call these, never fetch directly.
 * Used by: routes and components.
 */
import { http } from './client';
import type {
  Activity, BlockedRelease, CalendarItem, Card, ClientCaps, DiscoverItem, HistoryEvent, Indexer,
  Kind, LibraryStats, ListRow, Me, Person, PlayPlan, Preview, Profile, ProviderInfo, QualityDef, Release, ScanStatus, Settings,
  Shelf, TitlePage, Tonight,
} from './types';
import type { AdoptRequestItem, HandCandidate, HandDirs, HandJob } from './types';
import type { PersonHit, PersonPage, Scores, TitleDetails } from './types';
import type { TvDevice, TvFound, TvNow, Leftover, DownloadStats } from './types';
import type { SubtitleFilter, SubtitleMissing, SubtitleRow, SubtitleSite, SubtitleTrack, SubtitleCandidates } from './types';

const q = (params: Record<string, string | number | boolean | undefined | null>) => {
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== null && v !== '') sp.set(k, String(v));
  const s = sp.toString();
  return s ? `?${s}` : '';
};

export const reel = {
  // People and settings
  me: () => http.get<Me>('/me'),
  updateMe: (body: { name?: string; preferences?: Record<string, unknown> }) => http.patch<Me>('/me', body),
  changePassword: (current: string, next: string) => http.put<{ ok: boolean; token: string }>('/me/password', { current_password: current, new_password: next }),
  people: () => http.get<{ people: Person[] }>('/people'),
  addPerson: (body: { name: string; email: string; password: string; admin: boolean }) => http.post<Person>('/people', body),
  updatePerson: (id: string, body: { name?: string; email?: string; admin?: boolean; password?: string }) => http.patch<Person>(`/people/${id}`, body),
  removePerson: (id: string) => http.del<void>(`/people/${id}`),
  settings: () => http.get<Settings>('/settings'),
  saveSettings: (values: Record<string, unknown>) => http.put<Settings>('/settings', values),
  testService: (name: 'tmdb' | 'opensubtitles' | 'trakt') => http.post<{ ok: boolean }>(`/services/${name}/test`),
  testSAB: () => http.post<{ ok: boolean; version: string; categories: string[]; complete_dir: string }>('/services/sabnzbd/test'),
  storage: () => http.get<{ pictures_bytes: number; pictures: number; database_bytes: number }>('/storage'),

  /** The other suite apps Yard installed (GET /api/suite/apps, outside /v1); an empty list when none are set. */
  suiteApps: async (): Promise<unknown> => {
    const res = await authedFetch('/api/suite/apps');
    return res.ok ? res.json() : { apps: [] };
  },

  // Library
  titles: (params: { kind?: Kind; q?: string; filter?: string; sort?: string; limit?: number; offset?: number } = {}) =>
    http.get<{ total: number; titles: Card[] }>(`/titles${q(params)}`),
  title: (id: string) => http.get<TitlePage>(`/titles/${id}`),
  addTitle: (body: { kind: Kind; tmdb_id: number; following?: boolean; profile_id?: string; seasons?: 'all' | 'future' | 'latest' | 'none' }) =>
    http.post<TitlePage>('/titles', body),
  updateTitle: (id: string, body: { following?: boolean; seasons?: string; profile_id?: string }) => http.patch<TitlePage>(`/titles/${id}`, body),
  removeTitle: (id: string, deleteFiles: boolean) => http.del<void>(`/titles/${id}${q({ files: deleteFiles })}`),
  refreshTitle: (id: string) => http.post<TitlePage>(`/titles/${id}/refresh`),
  matchTitle: (id: string, tmdbId: number) => http.post<TitlePage>(`/titles/${id}/match`, { tmdb_id: tmdbId }),
  setFollowing: (id: string, body: { seasons?: Record<string, boolean>; episodes?: Record<string, boolean> }) => http.put<TitlePage>(`/titles/${id}/following`, body),
  rescanTitle: (id: string) => http.post<{ added: number; gone: number }>(`/titles/${id}/rescan`),
  deleteFile: (id: string) => http.del<void>(`/files/${id}`),
  scanStatus: () => http.get<ScanStatus>('/library/scan'),
  startScan: () => http.post<{ started: boolean; status: ScanStatus }>('/library/scan'),
  libraryStats: () => http.get<LibraryStats>('/library/stats'),
  calendar: (from?: string, to?: string, all?: boolean) => http.get<{ from: string; to: string; items: CalendarItem[] }>(`/calendar${q({ from, to, all })}`),
  history: (params: { limit?: number; title_id?: string; before?: string; before_id?: string } = {}) => http.get<{ events: HistoryEvent[] }>(`/history${q(params)}`),

  // Acquire
  search: (titleId: string, episodeIds?: string[], season?: number) => http.post<{ started: boolean }>('/search', { title_id: titleId, episode_ids: episodeIds, season }),
  releases: (titleId: string, opts: { episodeIds?: string[]; season?: number }) =>
    http.get<{ releases: Release[]; problems: string[] }>(`/releases${q({ title_id: titleId, episode_ids: opts.episodeIds?.join(','), season: opts.season })}`),
  grab: (key: string) => http.post<{ grab_id: string }>('/releases/grab', { key }),
  activity: () => http.get<Activity>('/activity'),
  leftovers: () => http.get<{ leftovers: Leftover[] }>('/downloads/leftovers'),
  /** Finished and failed downloads per day, and each indexer's calls and downloads per day, over 14 days (admins). */
  downloadStats: () => http.get<DownloadStats>('/downloads/stats'),
  deleteLeftover: (target: { grab_id: string } | { path: string }) => http.post<{ deleted: boolean; freed_bytes: number }>('/downloads/leftovers/delete', target),
  removeGrab: (id: string, blocklist: boolean) => http.del<void>(`/grabs/${id}${q({ blocklist })}`),
  retryGrab: (id: string) => http.post<{ retried?: boolean; searching?: boolean }>(`/grabs/${id}/retry`),
  dismissGrab: (id: string) => http.post<void>(`/grabs/${id}/dismiss`),
  blocklist: () => http.get<{ blocklist: BlockedRelease[] }>('/blocklist'),
  unblock: (id: string) => http.del<void>(`/blocklist/${id}`),
  indexers: () => http.get<{ indexers: Indexer[] }>('/indexers'),
  testNewIndexer: (body: { url: string; api_path?: string; api_key: string }) => http.post<{ ok: boolean }>('/indexers/test', body),
  addIndexer: (body: Partial<Pick<Indexer, 'name' | 'url' | 'api_path' | 'priority' | 'daily_api_limit' | 'daily_grab_limit'>> & { api_key: string; series_cats?: number[]; film_cats?: number[] }) =>
    http.post<Indexer>('/indexers', body),
  updateIndexer: (id: string, body: Partial<Pick<Indexer, 'name' | 'url' | 'api_path' | 'priority' | 'enabled' | 'daily_api_limit' | 'daily_grab_limit'>> & { api_key?: string; series_cats?: number[]; film_cats?: number[] }) =>
    http.patch<Indexer>(`/indexers/${id}`, body),
  removeIndexer: (id: string) => http.del<void>(`/indexers/${id}`),
  testIndexer: (id: string) => http.post<Indexer>(`/indexers/${id}/test`),
  profiles: () => http.get<{ profiles: Profile[] }>('/profiles'),
  qualities: () => http.get<{ qualities: QualityDef[] }>('/qualities'),
  addProfile: (body: Partial<Profile>) => http.post<Profile>('/profiles', body),
  updateProfile: (id: string, body: Partial<Profile>) => http.patch<Profile>(`/profiles/${id}`, body),
  removeProfile: (id: string) => http.del<void>(`/profiles/${id}`),

  // Playback
  play: (fileId: string, body: { caps: ClientCaps; audio_lang?: string; audio_stream?: number; start?: number; episode_id?: string }) => http.post<PlayPlan>(`/play/${fileId}`, body),
  ping: (sessionId: string) => http.post<void>(`/play/sessions/${sessionId}/ping`),
  closeSession: (sessionId: string) => http.del<void>(`/play/sessions/${sessionId}`),
  progress: (body: { title_id: string; episode_id?: string; position: number; duration: number; device?: string; session_id?: string }) =>
    http.put<{ finished: boolean } | undefined>('/progress', body),
  markWatched: (body: { title_id: string; episode_ids?: string[]; season?: number; up_to?: string; watched: boolean }) => http.post<{ changed: number }>('/progress/watched', body),
  tonight: () => http.get<Tonight>('/tonight'),

  // TVs the server commands (Apple TV)
  tvs: () => http.get<{ devices: TvDevice[] }>('/tv/devices'),
  tvFind: () => http.get<{ found: TvFound[] }>('/tv/find'),
  tvPair: (tv: { address: string; name?: string; model?: string; device_id?: string }) => http.post<{ pairing_id: string }>('/tv/pair', tv),
  tvPairFinish: (pairingId: string, code: string) => http.post<TvDevice>(`/tv/pair/${pairingId}`, { code }),
  tvForget: (id: string) => http.del<void>(`/tv/devices/${id}`),
  tvPlay: (id: string, body: { file_id: string; episode_id?: string; start?: number; audio_stream?: number; subtitle?: string }) => http.post<TvNow>(`/tv/devices/${id}/play`, body),
  tvNow: (id: string) => http.get<TvNow>(`/tv/devices/${id}/now`),
  tvControl: (id: string, body: { action: 'pause' | 'resume' | 'seek' | 'stop' | 'subtitle' | 'audio'; position?: number; subtitle?: string; audio_stream?: number }) =>
    http.post<TvNow>(`/tv/devices/${id}/control`, body),
  searchSubtitles: (fileId: string) => http.post<{ added: string[] }>(`/files/${fileId}/subtitles/search`),

  // Discover
  discover: (kind?: Kind | 'all') => http.get<{ shelves: Shelf[] }>(`/discover${q({ kind })}`),
  discoverList: (name: string, kind: Kind, page = 1) => http.get<{ page: number; total_pages: number; items: DiscoverItem[] }>(`/discover/list/${name}${q({ kind, page })}`),
  discoverSearch: (query: string, page = 1, signal?: AbortSignal) =>
    http.get<{ library: Card[]; results: DiscoverItem[]; people?: PersonHit[]; more?: boolean; error?: string }>(`/discover/search${q({ q: query, page: page > 1 ? page : undefined })}`, signal),
  preview: (kind: Kind, tmdbId: number) => http.get<Preview>(`/discover/title/${kind}/${tmdbId}`),
  providers: () => http.get<{ providers: ProviderInfo[]; selected: number[]; region: string }>('/discover/providers'),
  genres: (kind: Kind) => http.get<{ genres: { id: number; name: string }[] }>(`/discover/genres${q({ kind })}`),
  where: (ids: string[]) => http.get<{ where: Record<string, { id: number; name: string; logo: string }[]>; hide: boolean }>(`/discover/where${q({ ids: ids.join(',') })}`),
  dismiss: (kind: Kind, tmdbId: number) => http.post<void>('/discover/dismiss', { kind, tmdb_id: tmdbId }),
  undismiss: (kind: Kind, tmdbId: number) => http.del<void>(`/discover/dismiss/${kind}/${tmdbId}`),
  watchlist: () => http.get<{ items: DiscoverItem[] }>('/watchlist'),
  addToWatchlist: (item: { kind: Kind; tmdb_id: number; title?: string; year?: number; poster?: string }) => http.post<void>('/watchlist', item),
  removeFromWatchlist: (kind: Kind, tmdbId: number) => http.del<void>(`/watchlist/${kind}/${tmdbId}`),
  lists: () => http.get<{ lists: ListRow[] }>('/lists'),
  addList: (body: { name: string; source: 'trakt' | 'tmdb'; ref: string; auto_add: boolean }) => http.post<{ lists: ListRow[] }>('/lists', body),
  updateList: (id: string, body: { name?: string; auto_add?: boolean }) => http.patch<{ lists: ListRow[] }>(`/lists/${id}`, body),
  removeList: (id: string) => http.del<void>(`/lists/${id}`),
  syncList: (id: string) => http.post<{ list: ListRow; items: DiscoverItem[] }>(`/lists/${id}/sync`),
  listItems: (id: string) => http.get<{ list: ListRow; items: DiscoverItem[] }>(`/lists/${id}`),

  // --- Discover, the title page and person pages (stream F) ---
  /** The library title with this TMDB number (404 when it is not in the library). */
  titleByTmdb: (kind: Kind, tmdbId: number) => http.get<TitlePage>(`/titles/tmdb/${kind}/${tmdbId}`),
  /** TMDB's details of any title: facts, videos, the whole cast and crew, similar titles, where it streams. */
  titleDetails: (kind: Kind, tmdbId: number, signal?: AbortSignal) => http.get<TitleDetails>(`/discover/title/${kind}/${tmdbId}`, signal),
  /** OMDb's scores; `cached` answers kept scores only and never spends a call (hover cards). */
  ratings: (imdbId: string, cached = false, signal?: AbortSignal) => http.get<Scores>(`/ratings/${imdbId}${q({ cached: cached ? 1 : undefined })}`, signal),
  person: (id: number) => http.get<PersonPage>(`/discover/person/${id}`),
  testOMDb: () => http.post<{ ok: boolean }>('/services/omdb/test'),

  // --- Import files ---
  importFilesScan: (path: string) => http.post<HandJob>('/import-files/scan', { path }),
  importFilesScanStatus: (id: string) => http.get<HandJob>(`/import-files/scan/${id}`),
  importFilesAdopt: (items: AdoptRequestItem[], mode: 'link' | 'move') => http.post<HandJob>('/import-files/adopt', { items, mode }),
  importFilesAdoptStatus: (id: string) => http.get<HandJob>(`/import-files/adopt/${id}`),
  importFilesLast: () => http.get<{ scan: HandJob | null; adopt: HandJob | null }>('/import-files/last'),
  importFilesDirs: (path?: string) => http.get<HandDirs>(`/import-files/dirs${q({ path })}`),
  importFilesSearch: (kind: Kind, query: string, signal?: AbortSignal) =>
    http.get<{ candidates: HandCandidate[] }>(`/import-files/search${q({ kind, q: query })}`, signal),
};

// --- Report a problem (stream C) ---
import type { FileFacts, Problem, ProblemList, ProblemReport } from './types';

/** Problems with files (internal/problems): report one, follow it in Activity, turn its release down. */
export const reelProblems = {
  list: (state: 'open' | 'fixed' = 'open', titleId?: string) => http.get<ProblemList>(`/problems${q({ state, title_id: titleId })}`),
  report: (body: ProblemReport) => http.post<Problem>('/problems', body),
  setState: (id: string, state: 'fixed' | 'open') => http.patch<Problem>(`/problems/${id}`, { state }),
  replace: (id: string) => http.post<Problem>(`/problems/${id}/replace`),
  facts: (fileId: string) => http.get<FileFacts>(`/problems/facts/${fileId}`),
};

// --- Release safety ---
import type { NeverAddEntry } from './types';

/** Release safety: Keep waiting on a stalled download, and the never-add list of Settings › Discover. */
export const releaseSafety = {
  /** Restarts a stalled download's clock (POST /grabs/{id}/keep-waiting). */
  keepWaiting: (grabId: string) => http.post<void>(`/grabs/${grabId}/keep-waiting`),
  neverAdd: () => http.get<{ never_add: NeverAddEntry[] }>('/never-add'),
  removeNeverAdd: (id: string) => http.del<void>(`/never-add/${id}`),
};

// --- Health, logs and schedules ---
import type { HealthReport, JobStatus, LogLevel, LogPage } from './types';
import { ApiError } from './client';
import { authedFetch } from './session';

/** Admin only: Reel's health checks, its log and its background jobs. */
export const reelStatus = {
  health: () => http.get<HealthReport>('/health/checks'),
  checkNow: () => http.post<HealthReport>('/health/checks/run'),
  logs: (params: { level?: LogLevel | ''; area?: string; q?: string; before?: number; after?: number; limit?: number } = {}) =>
    http.get<LogPage>(`/logs${q(params)}`),
  /** A day of the log as a text file (today when no day is given); the file name comes with it. */
  downloadLog: async (day?: string): Promise<{ name: string; blob: Blob }> => {
    const res = await authedFetch(`/v1/logs/download${q({ day })}`);
    if (!res.ok) {
      const body = (await res.json().catch(() => null)) as { error_message?: string } | null;
      throw new ApiError(res.status, body?.error_message ?? `The server answered ${res.status}.`);
    }
    const name = /filename="([^"]+)"/.exec(res.headers.get('Content-Disposition') ?? '')?.[1] ?? 'reel.log';
    return { name, blob: await res.blob() };
  },
  jobs: () => http.get<{ jobs: JobStatus[]; running: boolean }>('/jobs'),
  runJob: (id: string) => http.post<JobStatus>(`/jobs/${id}/run`),
  setJobEvery: (id: string, every: string) => http.patch<JobStatus>(`/jobs/${id}`, { every }),
};

// --- Subtitles (stream D) ---
// Kept apart from `reel` so the parallel workstreams' additions do not collide; the same rules apply.

export const reelSubtitles = {
  missing: (filter?: SubtitleFilter) => http.get<SubtitleMissing>(`/subtitles/missing${q({ filter })}`),
  sites: () => http.get<{ sites: SubtitleSite[] }>('/subtitles/sites'),
  /** Search every file with a language missing or below the pass mark (in the background). */
  searchAll: () => http.post<{ started: boolean; files: number; searching: boolean }>('/subtitles/search', {}),
  /** Search one file now. */
  searchFile: (fileId: string) => http.post<{ added: string[]; replaced: string[]; rows: SubtitleRow[] }>('/subtitles/search', { file_id: fileId }),
  candidates: (fileId: string, lang: string) => http.get<SubtitleCandidates>(`/files/${fileId}/subtitles/candidates${q({ lang })}`),
  use: (fileId: string, body: { site: string; id: string; lang: string }) => http.post<SubtitleRow>(`/files/${fileId}/subtitles/use`, body),
  /** A candidate as a track the player can load, to watch with it before choosing. */
  preview: (fileId: string, c: { site: string; id: string; lang: string }) => http.get<SubtitleTrack>(`/files/${fileId}/subtitles/preview${q(c)}`),
  /** Save for everyone: a fixed copy beside the file; the original goes to the replaced folder. */
  saveTiming: (fileId: string, track: string, body: { offset_ms: number; fps_from?: number; fps_to?: number }) =>
    http.post<{ ok: boolean; track: string; name: string }>(`/files/${fileId}/subtitles/${track}/timing`, { ...body, scope: 'everyone' }),
};
