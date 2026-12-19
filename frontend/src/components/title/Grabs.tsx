/**
 * @file Grabs.tsx
 * @description The title's downloads in flight: the release (mono), which episodes, the coral meter and what is
 * left, the indexer. The page refreshes every 10 s while one is here, so the meter moves on its own.
 * Used by: TitleScreen.
 */
import { Link } from '@tanstack/react-router';
import type { ActiveGrab, TitlePage } from '@/api/types';
import { StateChip } from '@/components/ui/StateChip';
import { shortCode } from '@/lib/format';
import { grabLine } from './words';

function episodesOf(g: ActiveGrab, page: TitlePage): string {
  if (!g.episode_ids?.length) return '';
  const ids = new Set(g.episode_ids);
  const eps = page.seasons.flatMap((s) => s.episodes).filter((e) => ids.has(e.id));
  if (eps.length === 0) return '';
  if (eps.length > 2) {
    const seasons = [...new Set(eps.map((e) => e.season))];
    return seasons.length === 1 ? `Season ${seasons[0]}, ${eps.length} episodes` : `${eps.length} episodes`;
  }
  return eps.map((e) => shortCode(e.season, e.number)).join(', ');
}

export function Grabs({ page }: { page: TitlePage }) {
  if (page.grabs.length === 0) return null;
  return (
    <section aria-labelledby="ti-grabs-h">
      <div className="reel-row-head">
        <h2 id="ti-grabs-h">Arriving</h2>
        <Link to="/activity">All downloads in Activity</Link>
      </div>
      <ul className="reel-list">
        {page.grabs.map((g) => {
          const what = episodesOf(g, page);
          return (
            <li key={g.id} className="ti-grab">
              <div className="min-w-0">
                <div className="ti-grab-what">{[what, g.quality].filter(Boolean).join(' · ') || page.title.title}</div>
                <div className="ti-grab-name reel-mono">{g.release_name}</div>
                {g.state === 'downloading' && (
                  <div className="reel-meter ti-grab-meter" role="progressbar" aria-label={`Download of ${what || page.title.title}`} aria-valuenow={Math.round(g.progress)} aria-valuemin={0} aria-valuemax={100}>
                    <i style={{ width: `${Math.min(100, g.progress)}%` }} />
                  </div>
                )}
                <div className="ti-grab-line">
                  {grabLine(g)}
                  {g.indexer_name ? ` · from ${g.indexer_name}` : ''}
                </div>
                {g.error && <div className="ti-bad">{g.error}</div>}
              </div>
              <StateChip state={g.state} progress={g.progress} />
            </li>
          );
        })}
      </ul>
    </section>
  );
}
