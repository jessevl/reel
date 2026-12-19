/**
 * @file kinds.test.ts
 * @description Tests the report's rules: what "Then" starts as per kind, the links into stream D's subtitle tools,
 * how a problem names what it is about, and which episode a series' report starts at.
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import type { EpisodeView, Problem, TitlePage } from '@/api/types';
import { chooseSubtitleHref, defaultAction, problemName, timingHref } from './kinds';
import { startEpisode } from './report';

describe('report kinds', () => {
  it('defaults Then by kind', () => {
    expect(defaultAction('sound')).toBe('replace');
    expect(defaultAction('picture')).toBe('replace');
    expect(defaultAction('playback')).toBe('replace');
    expect(defaultAction('subtitles')).toBe('subtitles');
    expect(defaultAction('other')).toBe('tell');
    expect(defaultAction(null)).toBe('tell');
  });

  it('links into the subtitle tools', () => {
    expect(chooseSubtitleHref('t1', 'f1')).toBe('/title/t1?subtitles=f1');
    expect(timingHref('f1')).toBe('/play/f1?timing=1');
    expect(timingHref('f1', 'e1')).toBe('/play/f1?episode=e1&timing=1');
  });

  it('names a problem', () => {
    const p = { title: 'Severance', release_name: 'x', episode_id: 'e', season: 2, number: 7 } as Problem;
    expect(problemName(p)).toBe('Severance · S2 E7');
    expect(problemName({ ...p, episode_id: '' })).toBe('Severance');
  });
});

describe('startEpisode', () => {
  const ep = (id: string, number: number, extra: Partial<EpisodeView> = {}) =>
    ({ id, season: 1, number, file_id: `f${id}`, watched: false, position: 0, ...extra }) as EpisodeView;
  const page = (eps: EpisodeView[]) => ({ title: { kind: 'series' }, seasons: [{ number: 1, episodes: eps }] }) as unknown as TitlePage;

  it('starts at the one asked for, else the last one watched or started, else the first with a file', () => {
    const eps = [ep('a', 1, { watched: true }), ep('b', 2, { position: 30 }), ep('c', 3), ep('d', 4, { file_id: '' })];
    expect(startEpisode(page(eps), 'c')?.id).toBe('c');
    expect(startEpisode(page(eps), 'd')?.id).toBe('b');
    expect(startEpisode(page([ep('a', 1), ep('c', 3)]))?.id).toBe('a');
  });
});
