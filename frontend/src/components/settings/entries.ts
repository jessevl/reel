/**
 * @file entries.ts
 * @description Every setting search can find, as Frameer's settings kit's `SettingEntry`: its page, its row's label
 * (the words on the row, so a match opens the page at that row) and extra words that should find it ("dark" finds
 * Theme). The Settings pane's search, the phone list's search and the search popup read it.
 * Rules: a label is the row's label exactly; entries.test checks that each one is on its page.
 * Used by: SettingsNav (pane and phone list), search/settingsIndex.
 */
import type { SettingEntry } from '@frameer/settings';
import type { SectionId } from './model';

const e = (section: SectionId, label: string, keywords = ''): SettingEntry<SectionId> => ({ section, label, keywords });

export const SETTING_ENTRIES: ReadonlyArray<SettingEntry<SectionId>> = [
  e('account', 'Name', 'profile me'),
  e('account', 'E-mail', 'email address sign in'),
  e('account', 'Theme', 'dark light system appearance colour'),
  e('account', 'Password', 'change password sign in'),
  e('account', 'Sign out on this device', 'log out logout'),
  e('playback', 'Audio language', 'dub original track'),
  e('playback', 'When subtitles show', 'captions always off'),
  e('playback', 'Subtitle language', 'captions'),
  e('playback', 'Play the next episode automatically', 'autoplay countdown binge'),
  e('people', 'People', 'household members accounts admin users'),
  e('people', 'Signed in this week', 'statistics'),
  e('tvs', 'Paired', 'apple tv airplay play on tv'),
  e('tvs', 'Add by address', 'apple tv ip pair'),
  e('tvs', 'Address for TVs', 'airplay stream url http'),
  e('discover', 'Our streaming services', 'netflix disney providers subscriptions'),
  e('discover', 'Hide titles on our services', 'streaming providers'),
  e('discover', 'Follow a list', 'trakt tmdb list add'),
  e('discover', 'Never add', 'removed skip lists'),
  e('library', 'Series', 'folder root tv path'),
  e('library', 'Films', 'folder root movies path'),
  e('library', 'Write NFO files', 'kodi jellyfin metadata'),
  e('library', 'Keep replaced files', 'reel-replaced days delete'),
  e('library', 'Keep free', 'disk space margin gb'),
  e('library', 'Warn below', 'disk space health gb'),
  e('library', 'Scan the library', 'rescan scan now refresh'),
  e('library', 'On disk', 'size statistics files'),
  e('subtitles', 'Fetch subtitles', 'captions download'),
  e('subtitles', 'Add a language', 'subtitle languages order'),
  e('subtitles', 'Sites', 'opensubtitles podnapisi gestdown addic7ed'),
  e('subtitles', 'Episodes', 'pass mark score'),
  e('subtitles', 'Username', 'opensubtitles account'),
  e('subtitles', 'Check the account', 'opensubtitles test'),
  e('import-files', 'Import files', 'adopt folder old disk move copy'),
  e('downloads', 'Address', 'sabnzbd url port'),
  e('downloads', 'Check the connection', 'sabnzbd test'),
  e('downloads', "SABnzbd's path", 'path mapping remote'),
  e('downloads', "Reel's path", 'path mapping local'),
  e('downloads', 'Look for new releases every', 'rss minutes interval'),
  e('downloads', 'Tries per week', 'retry failed'),
  e('downloads', 'Missing titles searched per day', 'backlog search budget'),
  e('downloads', 'Left in downloads', 'leftovers statistics'),
  e('indexers', 'Indexers', 'newznab usenet nzb add'),
  e('indexers', 'Calls today', 'api limit usage statistics'),
  e('quality', 'Profiles', 'quality profile 1080p 4k upgrade cutoff codec'),
  e('services', 'TMDB', 'api key themoviedb'),
  e('services', 'Language', 'metadata titles summaries tmdb'),
  e('services', 'Region', 'country release dates streaming'),
  e('services', 'OMDb ratings', 'imdb rotten tomatoes metacritic api key'),
  e('services', 'Trakt', 'client id lists'),
  e('health', 'Health', 'problems status checks'),
  e('logs', 'Logs and schedules', 'jobs schedule log'),
  e('about', 'Version', 'about licence'),
  e('about', 'Pictures cache', 'storage posters database'),
];
