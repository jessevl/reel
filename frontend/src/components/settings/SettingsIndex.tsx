/**
 * @file SettingsIndex.tsx
 * @description `/settings`. Desktop: goes straight to the first page the person may open (Account), since the
 * list of pages is always beside the page there. Phone: Frameer's settings kit list (the search box, then the groups
 * as cards of rows), each opening its page, and the version at the foot, then the other installed suite apps (a phone has no rail
 * for the app switcher).
 * Used by: routes/_app.settings.index.
 */
import { Navigate } from '@tanstack/react-router';
import { SuiteAppsList, useIsMobile, useSuiteApps } from '@frameer/shell';
import { reel } from '@/api/reel';
import { Page } from '@/components/ui/Bar';
import { useIsAdmin } from '@/stores/auth';
import { visibleSections } from './model';
import { PhoneSettingsNav, SettingsVersion } from './SettingsNav';

/** The phone's app switcher; loads the list here, as the rail that loads it on desktop is not drawn. */
function PhoneSuiteApps() {
  const apps = useSuiteApps(reel.suiteApps);
  return <SuiteAppsList current="reel" apps={apps} />;
}

export function SettingsIndex() {
  const phone = useIsMobile();
  const admin = useIsAdmin();
  if (!phone) {
    const first = visibleSections(admin)[0];
    return <Navigate to="/settings/$section" params={{ section: first ? first.id : 'account' }} replace />;
  }
  return (
    <Page title="Settings" bleed>
      <nav className="px-3 pb-6 pt-2" aria-label="Settings sections">
        <PhoneSettingsNav />
        <SettingsVersion />
      </nav>
      <PhoneSuiteApps />
    </Page>
  );
}
