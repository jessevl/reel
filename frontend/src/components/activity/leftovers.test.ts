/**
 * @file leftovers.test.ts
 * @description The confirm sentence, the toast and the "and N more" cut of Left in downloads.
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import type { Leftover } from '@/api/types';
import { baseName, deleteQuestion, reasonsToShow } from './leftovers';

const file = (n: number) => ({ path: `/d/x/f${n}.mkv`, reason: 'why', size: 1 });
const base = { episodes: [], has_video: true, at: '', path: '/d/x', name: 'x' };

describe('deleteQuestion', () => {
  it('names the number of files and the size for a download', () => {
    const l = { ...base, kind: 'grab', files: [file(1), file(2), file(3)], size: 4.2 * 1024 ** 3 } as Leftover;
    expect(deleteQuestion(l)).toBe('Delete 3 files (4.2 GB) from the downloads folder? This cannot be undone.');
  });
  it('names the folder for a stray', () => {
    const l = { ...base, kind: 'stray', files: [], name: 'Old.Release', size: 1024 ** 2 } as Leftover;
    expect(deleteQuestion(l)).toContain('"Old.Release"');
  });
});

describe('reasonsToShow', () => {
  it('shows three and counts the rest, or all when expanded', () => {
    const files = [1, 2, 3, 4, 5].map(file);
    expect(reasonsToShow(files, false)).toEqual({ shown: files.slice(0, 3), more: 2 });
    expect(reasonsToShow(files, true).more).toBe(0);
    expect(reasonsToShow(files.slice(0, 3), false).more).toBe(0);
  });
  it('takes the file name from a path', () => {
    expect(baseName('/a/b/c.mkv')).toBe('c.mkv');
  });
});
