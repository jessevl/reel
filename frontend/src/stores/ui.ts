/**
 * @file ui.ts
 * @description The shell's own state on this device: whether the section pane is collapsed (Ctrl or Cmd + backslash,
 * kept across visits) and whether the floating pane is showing (compact windows and a collapsed pane). Frameer's
 * usePaneFromStore reads it by key, so the rail, the floating pane and the shortcut share one source.
 * Used by: components/shell/AppShell.
 */
import { create } from 'zustand';
import { KEYS } from '@/lib/storage-keys';

interface UIState {
  paneCollapsed: boolean;
  compactPaneOpen: boolean;
  setCompactPaneOpen: (open: boolean) => void;
  togglePane: () => void;
  toggleCompactPane: () => void;
  openPaneOnHover: () => void;
  closePaneOnLeave: () => void;
}

function readCollapsed(): boolean {
  try {
    return localStorage.getItem(KEYS.paneCollapsed) === '1';
  } catch {
    return false;
  }
}

export const useUI = create<UIState>((set, get) => ({
  paneCollapsed: readCollapsed(),
  compactPaneOpen: false,
  setCompactPaneOpen: (open) => set({ compactPaneOpen: open }),
  togglePane: () => {
    const next = !get().paneCollapsed;
    try {
      localStorage.setItem(KEYS.paneCollapsed, next ? '1' : '0');
    } catch {
      /* private mode */
    }
    set({ paneCollapsed: next, compactPaneOpen: false });
  },
  toggleCompactPane: () => set((s) => ({ compactPaneOpen: !s.compactPaneOpen })),
  openPaneOnHover: () => set({ compactPaneOpen: true }),
  closePaneOnLeave: () => set({ compactPaneOpen: false }),
}));
