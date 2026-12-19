/**
 * @file SettingsScreen.tsx
 * @description A page of Settings (`/settings/$section`). Desktop: the list of pages is the shell's pane; the stage has
 * the docked bar with the crumb "Settings › Page" ("Page" alone while the pane docks, its heading row saying Settings
 * in line with the bar) and the page's save status, then Frameer's settings kit page frame: a centred column (the
 * stage's width for Import files) that opens with the page's neutral icon tile, its title and one line, then the page.
 * Phone: the page full screen under its large title with Back to the list, the save status beside it (the frame's
 * title gives way to the large one, its line stays).
 * Rules: an unknown page goes to the first one; a page only admins may open says so to anyone else instead of
 * showing controls the server would refuse. Each page keeps its own save status (reset when you move on), and typed
 * text not saved yet asks before the page is left (UnsavedTextGuard). A link to a setting (`#set-…`, from search)
 * scrolls to its row, focuses its control and flashes it once.
 * Used by: routes/_app.settings.$section.
 */
import { useCallback, useEffect, useRef, useState, type ComponentType } from 'react';
import { Navigate, useRouterState } from '@tanstack/react-router';
import { SaveIndicator, type SaveState } from '@frameer/components/ui';
import { SettingsPageFrame } from '@frameer/settings';
import { Page } from '@/components/ui/Bar';
import { Empty } from '@/components/ui/Empty';
import { useIsAdmin } from '@/stores/auth';
import { settingsSection, visibleSections, type SectionId, type SettingsSection } from './model';
import { SETTING_ENTRIES } from './entries';
import { settingAnchor } from './anchor';
import { SaveReport } from './store';
import { UnsavedTextGuard } from './UnsavedTextGuard';
import { AccountSection } from './sections/AccountSection';
import { PlaybackSection } from './sections/PlaybackSection';
import { PeopleSection } from './sections/PeopleSection';
import { ServicesSection } from './sections/ServicesSection';
import { DownloadsSection } from './sections/DownloadsSection';
import { IndexersSection } from './sections/IndexersSection';
import { QualitySection } from './sections/QualitySection';
import { LibrarySection } from './sections/LibrarySection';
import { DiscoverSection } from './sections/DiscoverSection';
import { SubtitlesSection } from './sections/SubtitlesSection';
import { TvsSection } from './sections/TvsSection';
import { ImportFilesSection } from './sections/ImportFilesSection';
import { AboutSection } from './sections/AboutSection';
import { HealthScreen } from '@/components/health/HealthScreen';
import { LogsScreen } from '@/components/logbook/LogsScreen';
import './settings.css';

/** Pages that draw their own page (their bar, width and status line): Health, Logs and schedules. */
const PAGES: Partial<Record<SectionId, ComponentType>> = {
  health: HealthScreen,
  logs: LogsScreen,
};

const BODIES: Record<Exclude<SectionId, 'health' | 'logs'>, ComponentType> = {
  account: AccountSection,
  playback: PlaybackSection,
  people: PeopleSection,
  tvs: TvsSection,
  services: ServicesSection,
  downloads: DownloadsSection,
  indexers: IndexersSection,
  quality: QualitySection,
  library: LibrarySection,
  discover: DiscoverSection,
  subtitles: SubtitlesSection,
  'import-files': ImportFilesSection,
  about: AboutSection,
};

/** The save status of the open page: "Saved" fades after a moment, "Could not save" stays until the next save. */
function useSaveStatus() {
  const [status, setStatus] = useState<SaveState>('idle');
  const timer = useRef<number | undefined>(undefined);
  const report = useCallback((next: SaveState) => {
    window.clearTimeout(timer.current);
    setStatus(next);
    if (next === 'saved') timer.current = window.setTimeout(() => setStatus('idle'), 2500);
  }, []);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  return { status, report };
}

function SectionBody({ section, admin }: { section: SettingsSection; admin: boolean }) {
  if (section.admin && !admin) {
    return (
      <Empty picture="locked" icon="lock" title="Only an admin can change this">
        Ask whoever set up Reel in your household.
      </Empty>
    );
  }
  const Body = BODIES[section.id as keyof typeof BODIES];
  return <Body />;
}

/** The row on the page whose words are `label`: a kit row (its card's child), or the group a heading names. */
function findSetting(label: string): HTMLElement | null {
  const page = document.querySelector('[data-settings-page]');
  if (!page) return null;
  const walker = document.createTreeWalker(page, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (node.textContent?.trim() !== label) continue;
    const el = node.parentElement;
    if (!el) continue;
    return el.closest<HTMLElement>('section > div > div') ?? el.closest<HTMLElement>('section') ?? el;
  }
  return null;
}

/**
 * A link to a setting (`#set-…`, from search) scrolls to its row once the page has drawn it, focuses its control and
 * flashes the row once. Pages load their values first, so it looks for the row for up to two seconds.
 */
function useJumpToSetting(hash: string) {
  useEffect(() => {
    if (!hash.startsWith('set-')) return;
    const entry = SETTING_ENTRIES.find((e) => settingAnchor(e.label) === hash);
    if (!entry) return;
    let tries = 0;
    const timer = window.setInterval(() => {
      const row = findSetting(entry.label);
      if (!row && ++tries < 20) return;
      window.clearInterval(timer);
      if (!row) return;
      row.scrollIntoView({ block: 'center', behavior: 'smooth' });
      row.querySelector<HTMLElement>('input, select, textarea, button, a[href], [role="switch"]')?.focus({ preventScroll: true });
      row.classList.add('reel-st-flash');
      window.setTimeout(() => row.classList.remove('reel-st-flash'), 1800);
    }, 100);
    return () => window.clearInterval(timer);
  }, [hash]);
}

/** The page: the bar's crumb "Settings › Page" with the save status (Frameer's Page frame), then the kit's page frame. */
function SectionPage({ section, admin }: { section: SettingsSection; admin: boolean }) {
  const { status, report } = useSaveStatus();
  useJumpToSetting(useRouterState({ select: (s) => s.location.hash }));
  return (
    <Page title={section.label} parent={{ label: 'Settings', href: '/settings' }} actions={<SaveIndicator status={status} />} bleed>
      <SettingsPageFrame title={section.label} description={section.description} line={section.line} wide={section.wide}>
        <SaveReport.Provider value={report}>
          <SectionBody section={section} admin={admin} />
        </SaveReport.Provider>
      </SettingsPageFrame>
      <UnsavedTextGuard />
    </Page>
  );
}

export function SettingsScreen({ section: id }: { section: string }) {
  const admin = useIsAdmin();
  const section = settingsSection(id);
  if (!section) {
    const first = visibleSections(admin)[0];
    return <Navigate to="/settings/$section" params={{ section: first ? first.id : 'account' }} replace />;
  }
  const Own = PAGES[section.id];
  if (Own && admin) return <Own key={section.id} />;
  // Keyed by page: a new page starts at its top with its own status and drafts.
  return <SectionPage key={section.id} section={section} admin={admin} />;
}
