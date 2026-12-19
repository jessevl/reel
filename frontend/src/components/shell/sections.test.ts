/**
 * @file sections.test.ts
 * @description Which section a path belongs to; /search is no section any more (the palette is the search).
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import { sectionOf } from './sections';

describe('sectionOf', () => {
  it('maps paths to sections', () => {
    expect(sectionOf('/')).toBe('tonight');
    expect(sectionOf('/preview/film/1')).toBe('discover');
    expect(sectionOf('/settings/health')).toBe('settings');
  });
  it('knows no search section', () => {
    expect(sectionOf('/search')).toBeNull();
  });
});
