/**
 * @file fix.ts
 * @description Where a health problem is fixed: a Settings section id becomes "Settings › Subtitles"
 * (`/settings/subtitles`); an app route ("/activity", "/settings/logs?tab=schedules") keeps the label the server gave.
 * Used by: HealthScreen, HealthLine.
 */
import type { HealthRow } from '@/api/types';
import { settingsSection } from '@/components/settings/model';

/** The path and words of a row's fix, or null when it has none. */
export function fixOf(row: Pick<HealthRow, 'fix' | 'fix_label'>): { href: string; label: string } | null {
  const fix = row.fix ?? '';
  if (!fix) return null;
  if (fix.startsWith('/')) return { href: fix, label: row.fix_label || 'Open' };
  const section = settingsSection(fix);
  return { href: `/settings/${fix}`, label: `Settings › ${section ? section.label : fix}` };
}
