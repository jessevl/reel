/**
 * @file words.test.ts
 * @description The status pages' words for times and durations, and where a health fix leads.
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import { fixOf } from './fix';
import { sinceWords, took, untilWords } from './words';

describe('status words', () => {
  const now = Date.parse('2026-11-16T14:00:00Z');
  it('says how long ago and how long until', () => {
    expect(sinceWords('2026-11-16T13:59:40Z', now)).toBe('just now');
    expect(sinceWords('2026-11-16T13:58:00Z', now)).toBe('2 minutes ago');
    expect(sinceWords('2026-11-16T12:30:00Z', now)).toBe('an hour ago');
    expect(untilWords('2026-11-16T14:09:00Z', now)).toBe('in 9 min');
    expect(untilWords('2026-11-16T16:00:00Z', now)).toBe('in 2 h');
  });
  it('says durations', () => {
    expect(took(212)).toBe('212 ms');
    expect(took(3100)).toBe('3.1 s');
    expect(took(41_000)).toBe('41 s');
    expect(took(360_000)).toBe('6 min');
  });
  it('turns a fix into a link', () => {
    expect(fixOf({ fix: 'subtitles' })).toEqual({ href: '/settings/subtitles', label: 'Settings › Subtitles' });
    expect(fixOf({ fix: '/activity', fix_label: 'Open in Activity' })).toEqual({ href: '/activity', label: 'Open in Activity' });
    expect(fixOf({})).toBeNull();
  });
});
