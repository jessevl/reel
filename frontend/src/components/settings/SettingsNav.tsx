/**
 * @file SettingsNav.tsx
 * @description How a person finds a Settings page, from Frameer's settings kit: the pane's list (the search box, then
 * the pages under their group kickers with plain icons, the open one current; while the box has text the matching
 * settings replace them) and the phone's list (the search box, then the groups as cards of rows). Both list only the
 * pages the person may open; for admins Health carries how many problems need them.
 * Used by: SectionPane (desktop), SettingsIndex (phone).
 */
import { PhoneSettingsList, SettingsNav as KitSettingsNav, type SettingsBadge } from '@frameer/settings';
import { useIsAdmin } from '@/stores/auth';
import { useHealthSummary } from '@/components/health/store';
import { SETTINGS_LABELS, settingsGroups, settingsHref, type SectionId } from './model';
import { SETTING_ENTRIES } from './entries';

function useNavProps() {
  const admin = useIsAdmin();
  const { needsYou } = useHealthSummary();
  const badges: Partial<Record<SectionId, SettingsBadge>> = needsYou > 0 ? { health: { count: needsYou, label: `${needsYou} need you` } } : {};
  return { groups: settingsGroups(admin), entries: SETTING_ENTRIES, labels: SETTINGS_LABELS, href: settingsHref, badges };
}

/** The pane's list (desktop). */
export function SettingsNav() {
  return <KitSettingsNav {...useNavProps()} />;
}

/** The phone's `/settings` list. */
export function PhoneSettingsNav() {
  return <PhoneSettingsList {...useNavProps()} />;
}

/** "Reel 0.1.0": the foot of the phone's list. */
export function SettingsVersion() {
  return <p className="px-1 pt-4 text-[12px] text-[var(--ink-2)]">Reel {import.meta.env.VITE_APP_VERSION ?? 'dev'}</p>;
}
