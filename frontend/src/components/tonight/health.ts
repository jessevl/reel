/**
 * @file health.ts
 * @description Whether the outside services are set up, from the public /health answer: the one call outside
 * /v1 (it needs no sign-in, so it is not in api/reel). Read once when Tonight opens.
 * Used by: TonightScreen, Setup.
 */
import { useEffect, useState } from 'react';

export interface Health {
  services: { tmdb: boolean; sabnzbd: boolean; indexers: boolean; opensubtitles?: boolean };
}

/** /health once; null until it answers (or when it cannot be reached: then nothing is claimed missing). */
export function useHealth(): Health | null {
  const [health, setHealth] = useState<Health | null>(null);
  useEffect(() => {
    let alive = true;
    fetch('/health')
      .then((r) => (r.ok ? (r.json() as Promise<Health>) : null))
      .then((h) => {
        if (alive && h?.services) setHealth(h);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, []);
  return health;
}

export const STEPS = [
  { id: 'tmdb', label: 'A TMDB key', why: 'for titles, pictures and Discover', section: 'services' },
  { id: 'sabnzbd', label: 'SABnzbd', why: 'to download what you follow', section: 'downloads' },
  { id: 'indexers', label: 'An indexer', why: 'to find releases on Usenet', section: 'indexers' },
] as const;

export function missingSetup(h: Health | null): boolean {
  return !!h && STEPS.some((s) => !h.services[s.id]);
}
