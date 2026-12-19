/**
 * @file suite.ts
 * @description Whether Yard manages this Reel: the answer of /api/suite/info, fetched once and kept for the page's life (and in localStorage, so a managed sign-in page does not flash the password form). A failed fetch leaves the standalone defaults, so nothing managed is shown by mistake.
 * Used by: the sign-in and callback screens, the rail account menu, Settings (Account, People).
 */
import { useEffect } from 'react';
import { create } from 'zustand';
import { KEYS } from '@/lib/storage-keys';
import { fetchSuiteInfo, STANDALONE, type SuiteInfo } from '@/api/suite';

const INFO_KEY = KEYS.suiteInfo;

function cachedInfo(): SuiteInfo {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(INFO_KEY) ?? 'null');
    if (typeof parsed === 'object' && parsed !== null) {
      const p = parsed as Record<string, unknown>;
      if (p.managed === true && typeof p.yardUrl === 'string' && p.yardUrl) {
        return { managed: true, yardUrl: p.yardUrl, clientId: typeof p.clientId === 'string' ? p.clientId : 'reel', public: p.public === true };
      }
    }
  } catch {
    /* storage unavailable or not JSON: standalone until the server answers */
  }
  return STANDALONE;
}

interface SuiteState {
  info: SuiteInfo;
  loaded: boolean;
  load: () => Promise<void>;
}

let request: Promise<void> | null = null;

export const useSuite = create<SuiteState>((set) => ({
  info: cachedInfo(),
  loaded: false,
  load: () => {
    request ??= fetchSuiteInfo()
      .then((info) => {
        try {
          localStorage.setItem(INFO_KEY, JSON.stringify(info));
        } catch {
          /* private mode */
        }
        set({ info, loaded: true });
      })
      .catch(() => set({ loaded: true }));
    return request;
  },
}));

/** The managed state, fetched on first use. */
export function useSuiteInfo(): SuiteInfo & { loaded: boolean } {
  const info = useSuite((s) => s.info);
  const loaded = useSuite((s) => s.loaded);
  useEffect(() => {
    void useSuite.getState().load();
  }, []);
  return { ...info, loaded };
}
