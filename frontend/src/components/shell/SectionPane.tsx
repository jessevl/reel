/**
 * @file SectionPane.tsx
 * @description The section's pane, the first column inside the stage card: its pages as flat link rows under kickers,
 * Discover's ways in (DiscoverPane) and Settings' pages with their search (SettingsNav, Frameer's settings kit). The rows look like every suite app's pane
 * rows. The section's name is not drawn here: SectionPaneHeading is the pane's heading, which Frameer's AppFrame
 * draws as a row of the bar's height at the top of the pane (docked or floating), in line with the docked bar.
 * Used by: AppShell (docked in the card, and in the floating pane).
 */
import { PaneHeading } from '@frameer/shell';
import { DiscoverPane } from '@/components/discover/DiscoverPane';
import { SettingsNav } from '@/components/settings/SettingsNav';
import type { Section } from './sections';

/** The pane's name: the section's. */
function paneLabel(section: 'settings' | 'discover'): string {
  return section === 'settings' ? 'Settings' : 'Discover';
}

/** The pane's heading, drawn by the frame in line with the docked bar: the section's name. */
export function SectionPaneHeading({ section }: { section: 'settings' | 'discover' }) {
  return <PaneHeading title={paneLabel(section)} />;
}

export function SectionPane({ section }: { section: Section['id'] | null }) {
  if (section !== 'settings' && section !== 'discover') return null;
  return (
    <div className="flex h-full w-full flex-col px-2.5 pb-3 pt-2.5 [--icon-bg:var(--paper-2)]" data-testid="pane">
      {section === 'settings' ? (
        // Frameer's settings kit draws its search box and its own navigation landmark.
        <SettingsNav />
      ) : (
        <nav aria-label="Discover views" className="-mx-2.5 flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto px-2.5 py-0.5">
          <DiscoverPane />
        </nav>
      )}
    </div>
  );
}
