/**
 * @file settingsIndex.ts
 * @description What search can find in Settings: every page (its name and line) and every setting in it, from the
 * settings' own list of entries (components/settings/entries, which the Settings pane's search reads too), with extra
 * words that find a setting ("dark" finds Theme). A setting opens its page at `#set-<label>`.
 * Used by: SearchPalette.
 */
import { SETTINGS_SECTIONS, settingsSection, type SettingsSection } from '@/components/settings/model';
import { SETTING_ENTRIES } from '@/components/settings/entries';
import { settingAnchor } from '@/components/settings/anchor';

export interface SettingHit {
  label: string;
  section: SettingsSection;
  /** `#set-…` of the row, or '' for the page itself. */
  anchor: string;
  /** Extra words that find it. */
  keywords: string;
}

let index: SettingHit[] | null = null;

/** Every page and setting, once. */
export function settingsIndex(): Promise<SettingHit[]> {
  index ??= [
    ...SETTINGS_SECTIONS.map((section) => ({ label: section.label, section, anchor: '', keywords: '' })),
    ...SETTING_ENTRIES.flatMap((entry) => {
      const section = settingsSection(entry.section);
      if (!section || entry.label === section.label) return [];
      return [{ label: entry.label, section, anchor: settingAnchor(entry.label), keywords: entry.keywords }];
    }),
  ];
  return Promise.resolve(index);
}

/** Settings whose label, page or extra words hold every word typed, pages first; at most `max`. */
export function matchSettings(all: SettingHit[], query: string, admin: boolean, max = 4): SettingHit[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return [];
  return all
    .filter((h) => admin || !h.section.admin)
    .filter((h) => words.every((w) => `${h.label} ${h.section.label} ${h.keywords}`.toLowerCase().includes(w)))
    .sort((a, b) => Number(a.anchor !== '') - Number(b.anchor !== ''))
    .slice(0, max);
}
