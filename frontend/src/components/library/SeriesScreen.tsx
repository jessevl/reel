/**
 * @file SeriesScreen.tsx
 * @description The Series section (/series): the library's series as a grid, with filters and sort (LibraryScreen).
 * Used by: routes/_app.series.
 */
import { LibraryScreen } from './LibraryScreen';

export function SeriesScreen() {
  return <LibraryScreen kind="series" />;
}
