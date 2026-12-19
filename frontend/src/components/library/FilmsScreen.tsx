/**
 * @file FilmsScreen.tsx
 * @description The Films section (/films): the library's films as a grid, with filters and sort (LibraryScreen).
 * Used by: routes/_app.films.
 */
import { LibraryScreen } from './LibraryScreen';

export function FilmsScreen() {
  return <LibraryScreen kind="film" />;
}
