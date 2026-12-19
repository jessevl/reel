/**
 * @file scores.ts
 * @description OMDb's scores for a title, loaded after the page (or a hover card): null until they arrive or without an
 * IMDb id. `cached` asks only for kept scores, so a hover never spends one of the key's daily calls. And the short
 * vote counts the pills show ("312k").
 * Used by: Ratings (title hero), GrowCard (Discover).
 */
import { useEffect, useState } from 'react';
import { reel } from '@/api/reel';
import type { Scores } from '@/api/types';

/** "312k", "1.2M", "940". */
export function shortCount(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(n >= 10_000_000 ? 0 : 1)}M`;
  if (n >= 1000) return `${Math.round(n / 1000)}k`;
  return String(n);
}

export function useScores(imdbId: string | undefined, cached = false): Scores | null {
  const [scores, setScores] = useState<{ id: string; s: Scores } | null>(null);
  useEffect(() => {
    if (!imdbId) return;
    const ctrl = new AbortController();
    reel.ratings(imdbId, cached, ctrl.signal).then(
      (s) => setScores({ id: imdbId, s }),
      () => undefined,
    );
    return () => ctrl.abort();
  }, [imdbId, cached]);
  return scores && scores.id === imdbId ? scores.s : null;
}
