/**
 * @file AppShell.tsx
 * @description The signed-in frame, on Frameer's shell parts. Desktop: Frameer's AppFrame, the suite's frame: the rail on
 * the canvas (mark, Search, the sections; RailFoot with the app switcher when Yard listed other apps, Settings and the account), then one card holding the
 * section's pane (Discover's ways in, Settings' sections) and the stage; each page draws Frameer's DockedBar over the
 * stage (components/ui/Bar). The pane's heading (the section's name) is the frame's row of the bar's height at the top
 * of the pane, so one bar line runs across the card; while the pane docks, the shell tells the pages which section it
 * names (DockedSectionContext) and their breadcrumb starts below it. From 768 to 1100 px, and when the pane is
 * collapsed (Ctrl or Cmd + backslash), the pane floats over the stage and opens from the rail, with the same heading,
 * and the breadcrumb keeps the section. The Search button in the rail (and in every phone header) opens the palette, drawn here for both layouts. Phone (the device, Frameer's useIsMobile): the stage full screen
 * under each page's PhoneHeader, and the floating PhoneTabBar with Tonight, Discover, Series, Films and Activity.
 * Both layouts carry the TV bar (components/tvbar) while a paired TV plays Reel: a band at the bottom of the stage,
 * a capsule above the phone's tab bar.
 * Used by: routes/_app.
 */
import { useCallback, useEffect } from 'react';
import { Outlet, useRouterState } from '@tanstack/react-router';
import { AppFrame, PhoneTabBar, Rail, AppSwitcher, RailFoot, RailLink, useIsMobile, usePaneFromStore, useSuiteApps, type PhoneTab, type RailSection } from '@frameer/shell';
import { usePaper } from '@frameer/lib/paper';
import { reel } from '@/api/reel';
import { ReelMark } from '@/components/brand/ReelMark';
import { useUI } from '@/stores/ui';
import { AccountMenu } from './AccountMenu';
import { DockedSectionContext } from './dockedSection';
import { SectionPane, SectionPaneHeading } from './SectionPane';
import { SECTIONS, SETTINGS, hasPane, sectionOf } from './sections';
import { ActivityMark } from './ActivityMark';
import { SearchPalette } from '@/components/search/SearchPalette';
import { openSearch, useSearch } from '@/components/search/searchStore';
import { useSearchShortcut } from '@/components/search/useSearchShortcut';
import { useActivitySummary } from '@/stores/activitySummary';
import { useHealthSummary } from '@/components/health/store';
import { TvBand, TvCapsule } from '@/components/tvbar/TvBar';
import { useTvWatch } from '@/components/tvbar/store';

const PHONE_TABS = ['tonight', 'discover', 'series', 'films', 'activity'];

/** Ctrl or Cmd + backslash collapses or restores the docked pane, and opens or closes the floating one. */
function usePaneShortcut(toggle: () => void) {
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key === '\\') {
        event.preventDefault();
        toggle();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [toggle]);
}

export function AppShell() {
  usePaper();
  const phone = useIsMobile();
  const path = useRouterState({ select: (s) => s.location.pathname });
  const active = sectionOf(path);
  const withPane = hasPane(active);
  const pane = usePaneFromStore(
    useUI,
    { collapsed: 'paneCollapsed', open: 'compactPaneOpen', setOpen: 'setCompactPaneOpen', toggleCollapsed: 'togglePane', toggleOpen: 'toggleCompactPane', openOnHover: 'openPaneOnHover', closeOnLeave: 'closePaneOnLeave' },
    { none: !withPane },
  );
  usePaneShortcut(pane.toggle);
  const apps = useSuiteApps(reel.suiteApps, !phone);
  const summary = useActivitySummary();
  const health = useHealthSummary();
  const searching = useSearch((s) => s.open);
  const searchFirst = useSearch((s) => s.initial);
  const hideSearch = useSearch((s) => s.hide);
  const showSearch = useCallback(() => openSearch(), []);
  useSearchShortcut(showSearch);
  useTvWatch();

  const skipLink = (
    <a href="#main" className="sr-only z-[400] rounded-full bg-[var(--paper)] px-4 py-2 text-sm text-[var(--ink)] focus:not-sr-only focus:fixed focus:left-4 focus:top-4">
      Skip to content
    </a>
  );

  if (phone) {
    const tabs: PhoneTab[] = SECTIONS.filter((s) => PHONE_TABS.includes(s.id)).map((s) => ({ id: s.id, label: s.label, line: s.line, href: s.to }));
    return (
      <>
        {skipLink}
        <div className="reel-phone paper-surface flex h-dvh flex-col bg-[var(--paper)]">
          <main id="main" tabIndex={-1} aria-labelledby="stage-title" className="relative flex min-h-0 min-w-0 flex-1 flex-col outline-none">
            <Outlet />
          </main>
          <TvCapsule />
          <PhoneTabBar tabs={tabs} activeId={active ?? ''} label="Sections" />
        </div>
        {searching && <SearchPalette initial={searchFirst} onClose={hideSearch} />}
      </>
    );
  }

  const paneSection = active === 'settings' || active === 'discover' ? active : null;
  const sections: RailSection[] = [{ id: 'search', label: 'Search', line: 'search', title: 'Search (Ctrl K)', onSelect: showSearch }, ...SECTIONS.map((s) => ({ id: s.id, label: s.label, line: s.line, to: s.to }))];
  const settings: RailSection = { id: SETTINGS.id, label: SETTINGS.label, line: SETTINGS.line, to: SETTINGS.to };
  return (
    <>
      {skipLink}
      <AppFrame
        rail={
          <Rail
            mark={<ReelMark />}
            markLabel="Reel, go to Tonight"
            markHref="/"
            sections={sections}
            activeId={active ?? ''}
            hover={pane.hover}
            footer={
              <RailFoot
                apps={<AppSwitcher current="reel" apps={apps} />}
                settings={
                  <span className="reel-railmark">
                    <RailLink section={{ ...settings, title: health.needsYou ? `Settings: ${health.needsYou === 1 ? 'one thing needs' : `${health.needsYou} things need`} you` : undefined }} active={active === 'settings'} />
                    {health.needsYou > 0 && <span className="reel-railmark-dot" aria-hidden="true" />}
                  </span>
                }
                account={<AccountMenu />}
              />
            }
            navLabel="Sections"
            renderSection={(section, link) => (section.id === 'activity' ? <ActivityMark summary={summary}>{link}</ActivityMark> : link)}
          />
        }
        pane={paneSection ? <SectionPane section={paneSection} /> : undefined}
        paneHeading={paneSection ? <SectionPaneHeading section={paneSection} /> : undefined}
        paneState={pane}
        paneLabel={active === 'settings' ? 'Settings' : 'Discover'}
      >
        <main id="main" tabIndex={-1} aria-labelledby="stage-title" className="relative flex min-h-0 min-w-0 flex-1 flex-col outline-none [--stage-top:var(--bar-height)]">
          <DockedSectionContext.Provider value={paneSection && pane.docked ? `/${paneSection}` : null}>
            <Outlet />
          </DockedSectionContext.Provider>
          <TvBand />
        </main>
      </AppFrame>
      {searching && <SearchPalette initial={searchFirst} onClose={hideSearch} />}
    </>
  );
}
