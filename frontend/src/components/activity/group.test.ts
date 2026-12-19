/**
 * @file group.test.ts
 * @description groupFailures: same title and episodes fold together, newest first; other episodes stay apart.
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import type { GrabView } from '@/api/types';
import { groupFailures } from './group';

const grab = (id: string, title: string, episodes: string[], at: string): GrabView => ({ id, title_id: title, episodes, finished_at: at, grabbed_at: at, release_name: id }) as unknown as GrabView;

describe('groupFailures', () => {
  it('folds failures of one title and its episodes, newest first', () => {
    const groups = groupFailures([grab('a', 't1', [], '2026-11-14 01:00:00'), grab('b', 't1', [], '2026-11-14 03:00:00'), grab('c', 't2', ['e1'], '2026-11-14 02:00:00'), grab('d', 't2', ['e2'], '2026-11-14 00:00:00')]);
    expect(groups.map((g) => g.map((x) => x.id))).toEqual([['b', 'a'], ['c'], ['d']]);
  });
});
