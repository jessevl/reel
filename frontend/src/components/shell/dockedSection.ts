/**
 * @file dockedSection.ts
 * @description Which section's pane docks in the stage card, as its route ("/settings", "/discover"), or null while
 * the pane floats, is collapsed, or the screen has none. The docked pane's heading row names the section in line
 * with the bar, so a page whose parent is that section leaves it out of its breadcrumb (Page in components/ui/Bar).
 * Used by: AppShell (provides it), components/ui/Bar (reads it).
 */
import { createContext, useContext } from 'react';

export const DockedSectionContext = createContext<string | null>(null);

/** The route of the section whose pane docks beside the stage, or null. */
export function useDockedSection(): string | null {
  return useContext(DockedSectionContext);
}
