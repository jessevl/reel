/**
 * @file useSubtitleCount.ts
 * @description The number on Activity's Subtitles segment: groups with a language missing, below the pass mark, or a
 * reported subtitle problem (GET /v1/subtitles/missing's total), read on mount and every minute in a visible tab.
 * Used by: ActivityScreen. The rail or Tonight could show the same number.
 */
import { useEffect, useState } from 'react';
import { reelSubtitles } from '@/api/reel';

/** The count for the Subtitles tab: groups missing, below the pass mark, or with a problem. */
export function useSubtitleCount(): number | null {
  const [n, setN] = useState<number | null>(null);
  useEffect(() => {
    let alive = true;
    const load = () =>
      reelSubtitles.missing('missing').then(
        (m) => alive && setN(m.total),
        () => undefined,
      );
    void load();
    const t = window.setInterval(() => {
      if (!document.hidden) void load();
    }, 60_000);
    return () => {
      alive = false;
      window.clearInterval(t);
    };
  }, []);
  return n;
}
