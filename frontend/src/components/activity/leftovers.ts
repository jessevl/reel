/**
 * @file leftovers.ts
 * @description The words of "Left in downloads": the line under a leftover's name, the confirm sentence of Delete files and the
 * reasons shown first (three, then "and N more").
 * Used by: LeftoverRows, leftovers.test.
 */
import type { Leftover } from '@/api/types';
import { bytes } from '@/lib/format';

/** How many reasons show before "and N more". */
export const REASONS_SHOWN = 3;

/** The Delete files question, naming what goes and how much room it frees. */
export function deleteQuestion(l: Leftover): string {
  const what = l.kind === 'grab' && l.files.length > 0 ? `${l.files.length} ${l.files.length === 1 ? 'file' : 'files'}` : `"${l.name}"`;
  return `Delete ${what} (${bytes(l.size)}) from the downloads folder? This cannot be undone.`;
}

/** The toast after a delete. */
export function deletedLine(l: Leftover, freed: number): string {
  return `Deleted ${l.kind === 'grab' ? (l.title ?? l.name) : l.name} from the downloads folder. ${bytes(freed || l.size)} freed.`;
}

/** The reasons to show now: the first three, or all when expanded. */
export function reasonsToShow<T>(files: T[], expanded: boolean): { shown: T[]; more: number } {
  if (expanded || files.length <= REASONS_SHOWN) return { shown: files, more: 0 };
  return { shown: files.slice(0, REASONS_SHOWN), more: files.length - REASONS_SHOWN };
}

/** The file name of a path, for the reasons list. */
export function baseName(path: string): string {
  const i = path.lastIndexOf('/');
  return i < 0 ? path : path.slice(i + 1);
}
