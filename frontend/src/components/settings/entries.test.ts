/**
 * @file entries.test.ts
 * @description Settings' pages and search entries: what a member and an admin see in which groups, that every page id
 * stays (bookmarks, Health's fix links), and that each searchable setting's label is on its page (in the page's source,
 * or the page's own name), so search opens the page at a row that exists.
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import { searchSettings } from '@frameer/settings';
import { SETTING_ENTRIES } from './entries';
import { SETTINGS_LABELS, SETTINGS_SECTIONS, settingsGroups, type SectionId } from './model';

const sources = import.meta.glob<string>(['./sections/*Section.tsx', './sections/NeverAddCard.tsx'], { query: '?raw', import: 'default', eager: true });

/** The source files of a page. */
function pageSource(id: SectionId): string {
  const name = id.replace(/(^|-)(\w)/g, (_, __, c: string) => c.toUpperCase());
  return Object.entries(sources)
    .filter(([path]) => path.endsWith(`/${name}Section.tsx`) || (id === 'discover' && path.endsWith('/NeverAddCard.tsx')))
    .map(([, text]) => text)
    .join('\n');
}

describe('the pages', () => {
  it('keeps every page id', () => {
    expect(SETTINGS_SECTIONS.map((s) => s.id).sort()).toEqual(
      ['about', 'account', 'discover', 'downloads', 'health', 'import-files', 'indexers', 'library', 'logs', 'people', 'playback', 'quality', 'services', 'subtitles', 'tvs'].sort(),
    );
  });

  it('shows a member their own pages, the lists and About, in three groups', () => {
    const groups = settingsGroups(false);
    expect(groups.map((g) => [g.title, g.sections.map((s) => s.id)])).toEqual([
      ['You', ['account', 'playback']],
      ['Household', ['discover']],
      ['Reel', ['about']],
    ]);
  });

  it('shows an admin five groups', () => {
    expect(settingsGroups(true).map((g) => g.title)).toEqual(['You', 'Household', 'Library', 'Downloads', 'Reel']);
  });
});

describe('the search entries', () => {
  it('names a row that is on its page', () => {
    const missing = SETTING_ENTRIES.filter((e) => {
      if (e.label === SETTINGS_LABELS[e.section]) return false;
      if (e.label === 'Theme') return false; // the kit's ThemeCards heading
      const src = pageSource(e.section);
      return !src.includes(`"${e.label}"`) && !src.includes(`'${e.label}'`) && !src.includes(`>${e.label}<`);
    });
    expect(missing.map((e) => `${e.section}: ${e.label}`)).toEqual([]);
  });

  it('finds a setting by its extra words', () => {
    expect(searchSettings('dark', SETTINGS_LABELS, SETTING_ENTRIES).map((e) => e.label)).toEqual(['Theme']);
    expect(searchSettings('autoplay', SETTINGS_LABELS, SETTING_ENTRIES).map((e) => e.section)).toEqual(['playback']);
  });
});
