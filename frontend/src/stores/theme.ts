/**
 * @file theme.ts
 * @description The theme on this device: system, light or dark, kept in localStorage.
 * Used by: routes/__root (ThemeInitializer), Settings › Account.
 */
import { create } from 'zustand';
import { KEYS } from '@/lib/storage-keys';

export type Theme = 'system' | 'light' | 'dark';

function read(): Theme {
  try {
    const v = localStorage.getItem(KEYS.theme);
    return v === 'light' || v === 'dark' ? v : 'system';
  } catch {
    return 'system';
  }
}

export const useTheme = create<{ theme: Theme; set: (t: Theme) => void }>((set) => ({
  theme: read(),
  set: (theme) => {
    try {
      localStorage.setItem(KEYS.theme, theme);
    } catch {
      /* private mode */
    }
    set({ theme });
  },
}));
