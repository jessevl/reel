/**
 * @file types.ts
 * @description The shapes the /v1 API answers, as the Go handlers write them (backend/internal/*). Field names are the
 * server's (snake_case). Keep in step with the handlers: a renamed field is a bug in both places.
 * Used by: api/reel and every screen.
 */

export type Kind = 'series' | 'film';
export type State = 'available' | 'importing' | 'downloading' | 'queued' | 'wanted' | 'airs' | 'skipped';

export interface Person {
  id: string;
  name: string;
  email: string;
  admin: boolean;
  owner: boolean;
  last_login_at: string;
}

export interface Me {
  person: Person;
  preferences: Partial<Record<'player.audio_lang' | 'player.subtitle_lang' | 'player.subtitles' | 'player.autoplay_next' | 'player.skip_intro', unknown>>;
}

/** A title in the library as lists show it (library.Card). */
export interface Card {
  id: string;
  kind: Kind;
  tmdb_id: number;
  title: string;
  year: number;
  poster: string;
  backdrop: string;
  rating: number;
  status: string;
  following: boolean;
  match: 'matched' | 'needs_match' | '';
  state: State;
  have: number;
  aired: number;
  missing: number;
  active: number;
  progress: number;
  next_air: string;
  added_at: string;
  genres: string[];
  certification: string;
  runtime: number;
}

export interface Title {
  id: string;
  kind: Kind;
  tmdb_id: number;
  imdb_id: string;
  tvdb_id: number;
  title: string;
  original_title: string;
  original_language: string;
  sort_title: string;
  year: number;
  overview: string;
  tagline: string;
  status: string;
  genres: string[] | null;
  runtime: number;
  certification: string;
  networks: string[] | null;
  rating: number;
  votes: number;
  poster: string;
  backdrop: string;
  logo: string;
  first_air: string;
  last_air: string;
  next_air: string;
  release_date: string;
  digital_release: string;
  aliases: string[] | null;
  following: boolean;
  profile_id: string;
  folder: string;
  match: 'matched' | 'needs_match' | '';
  match_guesses: Suggestion[] | null;
  added_by: string;
  added_at: string;
  refreshed_at: string;
  searched_at: string;
}

export interface CastMember {
  id: number;
  name: string;
  character: string;
  picture: string;
}

export interface Suggestion {
  tmdb_id: number;
  kind: Kind;
  title: string;
  year: number;
  poster: string;
  rating: number;
  /** Set on title pages: the suggestion's state in the library. */
  library?: LibraryState;
}

export interface Provider {
  id: number;
  name: string;
  logo: string;
}

export interface Extra {
  cast: CastMember[] | null;
  creators: string[] | null;
  trailer: string;
  providers: Provider[] | null;
  providers_link: string;
  recommendations: Suggestion[] | null;
  collection: string;
  type: string;
}

export interface Sidecar {
  path: string;
  language: string;
  forced: boolean;
  hi: boolean;
  source: string;
}

export interface FileBrief {
  id: string;
  path: string;
  size: number;
  quality: string;
  release: string;
  summary: string;
  duration: number;
  subtitles: Sidecar[];
  embedded_subtitles: string[] | null;
  audio: string[] | null;
  added_at: string;
}

export interface ActiveGrab {
  id: string;
  title_id: string;
  episode_ids: string[] | null;
  release_name: string;
  state: 'queued' | 'downloading' | 'importing';
  progress: number;
  size: number;
  eta_seconds: number;
  quality: string;
  indexer_name: string;
  grabbed_at: string;
  error: string;
}

export interface Episode {
  id: string;
  title_id: string;
  season: number;
  number: number;
  absolute: number;
  name: string;
  overview: string;
  air_date: string;
  air_at: string;
  runtime: number;
  still: string;
  following: boolean;
  file_id: string;
  searched_at: string;
}

export interface EpisodeView extends Episode {
  state: State;
  file: FileBrief | null;
  grab: ActiveGrab | null;
  position: number;
  duration: number;
  watched: boolean;
}

export interface SeasonView {
  id: string;
  title_id: string;
  number: number;
  name: string;
  overview: string;
  poster: string;
  air_date: string;
  episode_count: number;
  following: boolean;
  episodes: EpisodeView[];
  have: number;
  aired: number;
  watched: number;
}

/** GET /v1/titles/{id} (library.Page). */
export interface TitlePage {
  title: Title;
  extra: Extra;
  state: State;
  seasons: SeasonView[];
  files: FileBrief[];
  grabs: ActiveGrab[];
  position: number;
  duration: number;
  watched: boolean;
  profile: string;
}

export interface LibraryState {
  id: string;
  state: State;
  progress: number;
}

/** A poster in Discover (discover.Item). */
export interface DiscoverItem {
  tmdb_id: number;
  kind: Kind;
  title: string;
  original_title: string;
  year: number;
  date: string;
  poster: string;
  backdrop: string;
  overview: string;
  rating: number;
  votes: number;
  library: LibraryState | null;
  watchlist: boolean;
  reason?: string;
}

export interface Shelf {
  id: string;
  title: string;
  reason: string;
  items: DiscoverItem[];
}

/** GET /v1/discover/title/{kind}/{tmdbId} (discover.Preview). */
export interface Preview extends DiscoverItem {
  tagline: string;
  genres: string[] | null;
  runtime: number;
  status: string;
  seasons: number;
  episodes: number;
  networks: string[] | null;
  certification: string;
  logo: string;
  extra: Extra;
  similar: DiscoverItem[] | null;
  digital_release: string;
  on_subscriptions: Provider[];
}

export interface ListRow {
  id: string;
  name: string;
  source: 'trakt' | 'tmdb';
  ref: string;
  auto_add: boolean;
  profile_id: string;
  synced_at: string;
  error: string;
  count: number;
}

/** Tonight (GET /v1/tonight). */
export interface ShelfItem {
  title_id: string;
  episode_id: string;
  file_id: string;
  kind: Kind;
  title: string;
  subtitle: string;
  poster: string;
  backdrop: string;
  still: string;
  position: number;
  duration: number;
  reason: string;
  updated_at: string;
}

export interface CalendarItem {
  date: string;
  kind: 'episode' | 'film';
  title_id: string;
  title: string;
  poster: string;
  backdrop: string;
  episode_id?: string;
  code?: string;
  name?: string;
  state: State;
  release?: 'digital' | 'cinema';
}

export interface Tonight {
  continue: ShelfItem[];
  next_up: ShelfItem[];
  arriving: Card[];
  new: ShelfItem[];
  upcoming: CalendarItem[];
}

/** Activity (GET /v1/activity). */
export interface GrabView {
  id: string;
  title_id: string;
  title: string;
  kind: Kind | '';
  poster: string;
  backdrop: string;
  episodes: string[];
  release_name: string;
  indexer: string;
  state: 'queued' | 'downloading' | 'importing' | 'imported' | 'failed' | 'removed';
  progress: number;
  size: number;
  eta_seconds: number;
  error: string;
  quality: string;
  trigger: string;
  grabbed_at: string;
  finished_at: string;
}

/** One entry of Activity's "Left in downloads" (GET /v1/downloads/leftovers): a download with files Reel could not place, or a stray folder. */
export interface Leftover {
  kind: 'grab' | 'stray';
  grab_id?: string;
  title_id?: string;
  title?: string;
  title_kind?: Kind | '';
  poster?: string;
  release_name?: string;
  episodes: string[];
  files: { path: string; reason: string; size: number }[];
  path: string;
  name: string;
  size: number;
  has_video: boolean;
  at: string;
}

export interface Indexer {
  id: string;
  name: string;
  url: string;
  api_path: string;
  series_cats: number[] | null;
  film_cats: number[] | null;
  caps: unknown;
  priority: number;
  enabled: boolean;
  daily_api_limit: number;
  daily_grab_limit: number;
  failing_since: string;
  last_error: string;
  disabled_until: string;
  rss_seen_at: string;
  has_key: boolean;
  usage: { api: number; grabs: number };
  health: 'ok' | 'failing' | 'disabled';
}

export interface Activity {
  active: GrabView[];
  needs_you: GrabView[];
  recent: GrabView[];
  sabnzbd: { configured: boolean; ok?: boolean; paused?: boolean; speed_bytes?: number; left_bytes?: number; time_left_seconds?: number; error?: string };
  failing_indexers: Indexer[];
  indexers: number;
  /** Problems nobody has fixed yet (internal/problems). */
  problems_open: number;
}

export interface HistoryEvent {
  id: string;
  title_id: string;
  title: string;
  poster: string;
  episode_ids: string[] | null;
  event: string;
  message: string;
  data: Record<string, unknown> | null;
  at: string;
}

export interface SizeLimit {
  MinMBPerMin: number;
  MaxMBPerMin: number;
}

export interface Pref {
  Term: string;
  Score: number;
}

export interface Profile {
  id: string;
  name: string;
  slug: string;
  qualities: string[];
  cutoff: string;
  sizes: Record<string, SizeLimit>;
  required: string[];
  blocked: string[];
  languages: string[];
  preferred: Pref[];
  upgrades: boolean;
  min_age_minutes: number;
  is_default: boolean;
  /** "efficient": among releases of the same quality prefer H.265 or AV1, still taking H.264. */
  codec: CodecPreference;
  titles: number;
}

export type CodecPreference = 'any' | 'efficient';

export interface QualityDef {
  name: string;
  rank: number;
  default_size: SizeLimit;
}

/** The interactive search panel (acquire.ReleaseView). */
export interface Release {
  key: string;
  name: string;
  indexer: string;
  size: number;
  age_hours: number;
  quality: string;
  languages: string[];
  group: string;
  grabs: number;
  score: number;
  accepted: boolean;
  reason: string;
  info_url: string;
}

export interface BlockedRelease {
  id: string;
  title_id: string;
  title: string;
  release_name: string;
  indexer: string;
  reason: string;
  at: string;
}

export interface ScanStatus {
  running: boolean;
  started: string;
  finished: string;
  folders: number;
  matched: number;
  needs_match: number;
  new_files: number;
  gone: number;
  error: string;
}

/** GET /v1/downloads/stats: 14 UTC days, oldest first, empty days as zeros. */
export interface DownloadStats {
  days: { day: string; finished: number; failed: number; bytes: number }[];
  indexers: { id: string; name: string; days: { day: string; api: number; grabs: number }[] }[];
}

export interface LibraryStats {
  series: number;
  films: number;
  episodes_on_disk: number;
  files: number;
  bytes: number;
  needs_match: number;
  free_bytes: Partial<Record<Kind, number>>;
  roots: Record<'series' | 'film', string>;
}

/** Playback (POST /v1/play/{fileId}). */
export interface ClientCaps {
  Containers: string[];
  Video: string[];
  Audio: string[];
  HDR: boolean;
  NativeHLS: boolean;
  MSE: boolean;
  Cast: boolean;
}

export interface SubtitleTrack {
  id: string;
  /** The track's name inside the HLS stream (master_url), unique per file; absent for a preview. */
  hls_name?: string;
  label: string;
  language: string;
  forced: boolean;
  hi: boolean;
  url: string;
  default: boolean;
}

export interface AudioTrack {
  stream: number;
  label: string;
  language: string;
  playable: boolean;
  selected: boolean;
}

export interface PlayItem {
  title_id: string;
  episode_id: string;
  file_id: string;
  kind: Kind;
  title: string;
  subtitle: string;
  backdrop: string;
  poster: string;
  logo: string;
  still: string;
}

export interface Chapter {
  Start: number; // nanoseconds
  End: number;
  Title: string;
}

export interface PlayPlan {
  method: 'direct' | 'remux' | 'unplayable';
  reason: string;
  url: string;
  hls: boolean;
  mime: string;
  /** The remux stream with its subtitles listed inside, for native HLS (AirPlay shows only those). */
  master_url?: string;
  session_id: string;
  start_at: number;
  duration: number;
  video: string;
  audio: AudioTrack[];
  subtitles: SubtitleTrack[];
  summary: string;
  chapters: Chapter[];
  resume: number;
  item: PlayItem;
  next: PlayItem | null;
  download: string;
  /** The selected audio is re-encoded to AAC by the server (the picture is copied). */
  audio_convert: boolean;
}

/** A streaming service from TMDB (GET /v1/discover/providers). */
export interface ProviderInfo {
  provider_id: number;
  provider_name: string;
  logo_path: string;
  display_priority: number;
}

export type Settings = Record<string, unknown> & { user?: Record<string, unknown> };

// --- Import files ---

/** What a file found by Import files is (GET /v1/import-files/scan/{id}). */
export type HandStatus = 'matched' | 'unsure' | 'not_matched' | 'already_here';

/** A title a file may be: in the library (title_id) or at TMDB. */
export interface HandCandidate {
  title_id?: string;
  tmdb_id: number;
  kind: Kind;
  title: string;
  year: number;
  poster: string;
  in_library: boolean;
}

export interface HandItem {
  id: string;
  path: string;
  name: string;
  /** Relative to the scanned folder; "" at its top. */
  folder: string;
  size: number;
  /** What the name looks like. */
  kind: Kind;
  parsed: { title: string; year: number; season: number; episodes: number[] };
  quality: string;
  media: { minutes: number; resolution: number; summary: string; audio: string[]; subtitles: number } | null;
  /** Languages of the sidecar subtitles beside it ("" when a name says none). */
  subtitles: string[];
  status: HandStatus;
  why: string;
  match: HandCandidate | null;
  /** -1 for films and files whose episode is unknown. */
  season: number;
  episodes: number[];
  episode_name: string;
  candidates: HandCandidate[];
  existing: { file_id: string; path: string; quality: string } | null;
}

export interface AdoptResult {
  path: string;
  status: 'imported' | 'skipped' | 'failed';
  message: string;
  title_id: string;
  title: string;
  dest: string;
  how: '' | 'linked' | 'copied' | 'moved';
  replaced: string[];
}

/** A scan or an adoption running in the background. A running scan comes without its items. */
export interface HandJob {
  id: string;
  kind: 'scan' | 'adopt';
  path?: string;
  mode?: 'link' | 'move';
  running: boolean;
  started: string;
  finished: string;
  done: number;
  total: number;
  error: string;
  items: HandItem[];
  counts: Partial<Record<HandStatus | AdoptResult['status'], number>>;
  videos: number;
  subtitle_files: number;
  seconds: number;
  truncated: boolean;
  results: AdoptResult[];
}

export interface AdoptRequestItem {
  path: string;
  title_id?: string;
  kind?: Kind;
  tmdb_id?: number;
  season?: number;
  episode?: number;
  replace?: boolean;
}

export interface HandDirs {
  path: string;
  parent: string;
  library: boolean;
  dirs: { name: string; path: string; library: boolean }[];
  places: { label: string; path: string }[];
}

// --- Report a problem (stream C) ---

export type ProblemKind = 'picture' | 'sound' | 'subtitles' | 'playback' | 'other';
export type ProblemAction = 'replace' | 'tell' | 'subtitles';
export type ProblemState = 'open' | 'replacing' | 'fixed';

/** What the server knows about a file's languages (GET /v1/problems/facts/{fileId}, problems.Facts). */
export interface FileFacts {
  file_id: string;
  release: string;
  probed: boolean;
  audio: string[];
  audio_unknown: number;
  claimed: string[];
  claimed_by_name: boolean;
  subtitles: string[];
  mismatch: boolean;
  /** "This file has Italian audio only; the release name said English." */
  sentence: string;
  /** "Italian audio only." on a mismatch, else "". */
  short: string;
}

/** POST /v1/problems. */
export interface ProblemReport {
  title_id: string;
  episode_id?: string;
  file_id?: string;
  kind: ProblemKind;
  detail?: string;
  note?: string;
  source: 'player' | 'title';
  action: ProblemAction;
  /** What the player knew (position, tracks, how it played, a fault). */
  context?: Record<string, unknown>;
}

/** A problem as Activity shows it (problems.View). */
export interface Problem {
  id: string;
  title_id: string;
  title: string;
  title_kind: Kind | '';
  poster: string;
  episode_id: string;
  season: number;
  number: number;
  episode_name: string;
  file_id: string;
  file_gone: boolean;
  kind: ProblemKind;
  detail: string;
  /** "Sound: wrong language". */
  label: string;
  note: string;
  /** The server's fact at report time ("Italian audio only."), or "". */
  facts: string;
  reporter: { id: string; name: string };
  source: 'player' | 'title';
  action: ProblemAction;
  state: ProblemState;
  resolution: string;
  release_name: string;
  context: Record<string, unknown>;
  replacement: { grab_id: string; release_name: string; state: GrabView['state']; progress: number; eta_seconds: number; size: number; error: string } | null;
  /** A search ran since the release was turned down. */
  looked: boolean;
  fixed_by: { id: string; name: string } | null;
  created_at: string;
  updated_at: string;
  fixed_at: string;
  replace_at: string;
}

/** GET /v1/problems. */
export interface ProblemList {
  problems: Problem[];
  open: number;
  fixed: number;
}

// --- Release safety ---
// The fields below merge into the interfaces above (TypeScript declaration merging), so other blocks stay untouched.

export interface Release {
  /** No size or posting date yet: Reel does not take it on its own; a person still may ("Grab anyway"). */
  held: boolean;
}

export interface GrabView {
  /** When the progress last rose, once that is 6 hours ago; "" otherwise. At 24 hours Reel tries another release. */
  stalled_since: string;
  /** The download finished but the library's disk is short of space; `error` says how much. Listed under Needs you. */
  needs_space: boolean;
}

/** A title a list's sync never adds again (GET /v1/never-add). */
export interface NeverAddEntry {
  id: string;
  kind: Kind;
  tmdb_id: number;
  title: string;
  year: number;
  reason: string;
  added_at: string;
}

// --- Health, logs and schedules ---

/** A health check's answer. */
export type HealthState = 'ok' | 'warn' | 'bad';

/** One row of the Health page (GET /v1/health/checks). */
export interface HealthRow {
  id: string;
  group: string;
  name: string;
  state: HealthState;
  sentence: string;
  right?: string;
  /** A Settings section id ("subtitles") or an app route ("/activity"). */
  fix?: string;
  fix_label?: string;
  /** The problem as a clause ("OpenSubtitles refused its key"). */
  short?: string;
  /** A problem seen once: it counts when the next run sees it too. */
  pending: boolean;
  since: string;
}

export interface HealthSummary {
  state: HealthState;
  needs_you: number;
  title: string;
  sentence: string;
  /** RFC 3339; empty before the first run. */
  checked_at: string;
  every_minutes: number;
  first?: HealthRow;
}

export interface HealthReport {
  summary: HealthSummary;
  groups: { name: string; rows: HealthRow[] }[];
}

export type LogLevel = 'info' | 'warn' | 'error';

export interface LogEntry {
  /** The cursor: before= and after= take it. */
  id: number;
  time: string;
  level: LogLevel;
  area: string;
  message: string;
  details?: { key: string; value: string }[];
}

export interface LogPage {
  entries: LogEntry[];
  more: boolean;
  today: number;
  kept_days: number;
  areas: string[];
}

export interface JobChoice {
  id: string;
  label: string;
}

/** A background job (GET /v1/jobs). */
export interface JobStatus {
  id: string;
  name: string;
  description: string;
  every: string;
  every_label: string;
  choices: JobChoice[];
  fixed: boolean;
  running: boolean;
  started_at?: string;
  progress?: { done: number; total: number };
  last: { started_at: string; duration_ms: number; summary: string; failed: boolean } | null;
  next_at?: string;
  late: boolean;
  quiet: boolean;
  interval_seconds: number;
}

// --- Discover, the title page and person pages (stream F) ---
// Fields the server added to shapes above; TypeScript merges these declarations with the ones above.

export interface DiscoverItem {
  /** Returning soon: the date the next episode airs, and which ("Season 5", "S5 E3"). */
  when?: string;
  note?: string;
  /** Popular in your household: who watched or added it lately. */
  who?: string[];
}

export interface Shelf {
  /** Posters by default; "collections" carries cards, "decades" tiles. */
  type?: 'collections' | 'decades';
  collections?: CollectionCard[];
  decades?: DecadeTile[];
}

export interface Extra {
  /** A film's TMDB collection (0: none). */
  collection_id?: number;
}

export interface CalendarItem {
  /** The title's TMDB number, for its address. */
  tmdb_id?: number;
}

export interface ShelfItem {
  /** The title's TMDB number, for its address. */
  tmdb_id?: number;
}

/** A TMDB collection the library has part of (Finish the collection). */
export interface CollectionCard {
  id: number;
  name: string;
  poster: string;
  backdrop: string;
  parts: DiscoverItem[];
  have: number;
}

/** By decade: opens the list decade-<year>. */
export interface DecadeTile {
  year: number;
  label: string;
  backdrop: string;
}

/** One of a title's YouTube videos (played only when someone presses play). */
export interface Video {
  key: string;
  name: string;
  type: 'Trailer' | 'Teaser' | 'Clip' | 'Featurette';
  official: boolean;
  published_at: string;
}

export interface CrewMember {
  id: number;
  name: string;
  job: string;
  picture: string;
}

/** GET /v1/discover/title/{kind}/{tmdbId}: TMDB's half of the title page. */
export interface TitleDetails extends Preview {
  imdb_id: string;
  videos: Video[] | null;
  /** The whole cast; extra.cast holds the first 15. */
  cast: CastMember[] | null;
  crew: CrewMember[] | null;
  collection?: { id: number; name: string };
}

/** GET /v1/ratings/{imdbId}: OMDb's scores (zero is unknown). */
export interface Scores {
  set_up: boolean;
  found: boolean;
  imdb_rating: number;
  imdb_votes: number;
  rotten_tomatoes: number;
  metacritic: number;
  error?: string;
}

/** One title in a person's filmography. */
export interface PersonCredit extends DiscoverItem {
  roles: string[];
  departments: string[];
  episodes: number;
  popularity: number;
}

/** GET /v1/discover/person/{id}. */
/** A person in the search answer: enough for a row that opens the person's page. */
export interface PersonHit {
  id: number;
  name: string;
  department: string;
  picture: string;
}

export interface PersonPage {
  id: number;
  name: string;
  known_for: string;
  birthday: string;
  deathday: string;
  place_of_birth: string;
  biography: string;
  picture: string;
  imdb_id: string;
  homepage: string;
  credits: PersonCredit[];
  known_for_titles: DiscoverItem[];
  often_with: { id: number; name: string; picture: string; titles: string[] }[];
}

// --- Subtitles (stream D) ---

export type SubtitleState = 'missing' | 'below' | 'ok';
export type SubtitleFilter = 'missing' | 'below' | 'problems';

/** One group of Activity › Subtitles (GET /v1/subtitles/missing): a film, or a series season in one state. */
export interface SubtitleGroup {
  key: string;
  title_id: string;
  title: string;
  kind: Kind;
  poster: string;
  season: number;
  /** "S2 E7", "S1 E1–E6", "S3"; empty for a film. */
  episodes: string;
  file_ids: string[];
  /** The first file that needs a person, and its first language that is not ok (for Choose…). */
  file_id: string;
  lang: string;
  langs: { lang: string; state: SubtitleState }[];
  last_searched: string;
  next_search: string;
  reason: string;
  filter: SubtitleFilter;
}

export interface SubtitleMissing {
  counts: Record<SubtitleFilter, number>;
  total: number;
  next_search: string;
  searching: boolean;
  pass_marks: { film: number; episode: number };
  groups: SubtitleGroup[];
}

/** A subtitle site and how it is doing (GET /v1/subtitles/sites). */
export interface SubtitleSite {
  id: 'opensubtitles' | 'podnapisi' | 'gestdown';
  name: string;
  films: boolean;
  series: boolean;
  needs_key: boolean;
  enabled: boolean;
  state: 'off' | 'no_key' | 'key_set' | 'key_refused' | 'no_key_needed' | 'not_answering' | 'limit';
  note: string;
}

/** One candidate in the subtitle chooser, scored 0–100 with its reason. */
export interface SubtitleCandidate {
  site: string;
  site_name: string;
  id: string;
  lang: string;
  release: string;
  hash_match: boolean;
  hearing_impaired: boolean;
  forced: boolean;
  machine_translated: boolean;
  fps?: number;
  downloads: number;
  score: number;
  pass: boolean;
  refused: boolean;
  reason: string;
  tags: string[];
}

/** A file's state for one language (a subtitle_wants row). */
export interface SubtitleRow {
  id: string;
  file_id: string;
  lang: string;
  state: SubtitleState;
  have: '' | 'embedded' | 'disk' | 'fetched' | 'chosen';
  score: number;
  best: number;
  site: string;
  reason: string;
  searched_at: string;
  next_at: string;
}

export interface SubtitleCandidates {
  file_id: string;
  title_id: string;
  lang: string;
  label: string;
  kind: 'film' | 'episode';
  pass_mark: number;
  sites: number;
  problems: { site: string; message: string }[];
  candidates: SubtitleCandidate[];
  current: SubtitleRow | null;
}

/** A TV paired with Reel (an Apple TV), which the server tells what to play. */
export interface TvDevice {
  id: string;
  name: string;
  model: string;
  address: string;
  /** What Reel plays on it now, when it does. */
  now: TvNow | null;
}

/** What a TV plays, as the server follows it. Times are media time in seconds. */
export interface TvNow {
  device_id: string;
  device: string;
  state: 'loading' | 'playing' | 'paused' | 'stopped' | 'ended' | 'failed';
  position: number;
  duration: number;
  error: string;
  file_id: string;
  episode_id: string;
  item: PlayItem;
  next: PlayItem | null;
  subtitle: string;
  subtitles: SubtitleTrack[];
  audio: AudioTrack[];
  summary: string;
  by: string;
  by_id: string;
  version: number;
}

/** A TV found on the network (Settings › TVs). */
export interface TvFound {
  name: string;
  model: string;
  address: string;
  device_id: string;
  needs_code: boolean;
  paired: boolean;
}
