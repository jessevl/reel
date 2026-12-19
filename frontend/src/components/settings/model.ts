/**
 * @file model.ts
 * @description Settings' pages as Frameer's settings kit's data (`SettingsGroupDef`): their ids (the `/settings/$section`
 * param), names, neutral line icons, the one line under each name, and who may open them, in five groups a person
 * recognises by what they hold: **You** (Account, Playback), **Household** (People, TVs, Discover), **Library**
 * (Library, Subtitles, Import files), **Downloads** (Downloads, Indexers, Quality) and **Reel** (Services, Health, Logs and
 * schedules, About). Admins manage the household's settings; everyone else sees Account, Playback, Discover (the lists)
 * and About.
 * Rules: the order here is the order of the lists, and the first page a person may open is where `/settings` goes on
 * the desktop. A page id never changes: it is in people's bookmarks and in Health's fix links. Light on purpose: the
 * pane, the phone's list, search and the routes read it, while the pages are their own chunks.
 * Used by: SettingsNav, SettingsScreen, SettingsIndex, search (settingsIndex), health (fix).
 */
import type { SettingsGroupDef, SettingsPageDef } from '@frameer/settings';

export type SectionId =
  | 'account'
  | 'playback'
  | 'people'
  | 'tvs'
  | 'discover'
  | 'library'
  | 'subtitles'
  | 'import-files'
  | 'downloads'
  | 'indexers'
  | 'quality'
  | 'services'
  | 'health'
  | 'logs'
  | 'about';

export interface SettingsSection extends SettingsPageDef<SectionId> {
  /** The group it is listed under. */
  group: string;
  /** Only admins see it. Discover is open to everyone: its lists are; its services part checks again. */
  admin: boolean;
  /** The stage's width (a table), instead of the reading column. */
  wide?: boolean;
}

type Page = Omit<SettingsSection, 'group' | 'only'>;

const page = (p: Omit<Page, 'admin'>, admin = true): Page => ({ ...p, admin });

const GROUPS: ReadonlyArray<{ title: string; pages: Page[] }> = [
  {
    title: 'You',
    pages: [
      page({ id: 'account', label: 'Account', line: 'user', description: 'Your name, password and theme.' }, false),
      page({ id: 'playback', label: 'Playback', line: 'play', description: 'Audio, subtitles and the next episode, for you.' }, false),
    ],
  },
  {
    title: 'Household',
    pages: [
      page({ id: 'people', label: 'People', line: 'people', description: 'Who can sign in, and who manages Reel.' }),
      page({ id: 'tvs', label: 'TVs', line: 'monitor', description: 'Apple TVs to play on over AirPlay.' }),
      page({ id: 'discover', label: 'Discover', line: 'sparkle', description: 'Streaming services and the lists you follow.' }, false),
    ],
  },
  {
    title: 'Library',
    pages: [
      page({ id: 'library', label: 'Library', line: 'folder', description: 'Folders, files, free space and the scan.' }),
      page({ id: 'subtitles', label: 'Subtitles', line: 'text', description: 'Languages, sites and pass marks.' }),
      page({ id: 'import-files', label: 'Import files', line: 'inbox', description: 'Films and episodes from a folder outside the library.', wide: true }),
    ],
  },
  {
    title: 'Downloads',
    pages: [
      page({ id: 'downloads', label: 'Downloads', line: 'download', description: 'SABnzbd, categories and how hard Reel looks.' }),
      page({ id: 'indexers', label: 'Indexers', line: 'server', description: 'The Usenet indexers Reel searches.' }),
      page({ id: 'quality', label: 'Quality', line: 'sliders', description: 'Which releases Reel takes, and when it stops upgrading.' }),
    ],
  },
  {
    title: 'Reel',
    pages: [
      page({ id: 'services', label: 'Services', line: 'key', description: 'TMDB, OMDb and Trakt.' }),
      page({ id: 'health', label: 'Health', line: 'activity', description: 'Whether everything Reel needs answers.' }),
      page({ id: 'logs', label: 'Logs and schedules', line: 'terminal', description: 'What Reel did, and when its jobs run.' }),
      page({ id: 'about', label: 'About', line: 'info', description: 'Version, storage and credits.' }, false),
    ],
  },
];

export const SETTINGS_SECTIONS: readonly SettingsSection[] = GROUPS.flatMap((g) => g.pages.map((p) => ({ ...p, group: g.title, only: p.admin ? 'admins' : undefined })));

export function settingsSection(id: string): SettingsSection | undefined {
  return SETTINGS_SECTIONS.find((s) => s.id === id);
}

/** The pages a person may open, in list order. */
export function visibleSections(admin: boolean): SettingsSection[] {
  return SETTINGS_SECTIONS.filter((s) => admin || !s.admin);
}

/** The groups a person sees, each with the pages they may open (a group left with none is left out). */
export function settingsGroups(admin: boolean): Array<SettingsGroupDef<SectionId> & { sections: SettingsSection[] }> {
  return GROUPS.map((g) => ({ title: g.title, sections: visibleSections(admin).filter((s) => s.group === g.title) })).filter((g) => g.sections.length > 0);
}

/** Every page's label by its id. */
export const SETTINGS_LABELS = Object.fromEntries(SETTINGS_SECTIONS.map((s) => [s.id, s.label])) as Record<SectionId, string>;

export function settingsHref(id: SectionId): string {
  return `/settings/${id}`;
}
