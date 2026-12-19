/**
 * @file GrowCard.tsx
 * @description The hover card itself (see useHoverCard for when it opens): the backdrop with the title and a Trailer
 * button that plays inside the card only when pressed; Add and follow (or the library state), the watchlist, the
 * poster's … menu and Details; the facts line with IMDb's rating when Reel already has it (a kept score, never an
 * OMDb call); the reason and the service that carries it.
 * Used by: useHoverCard.
 */
import { useEffect, useState } from 'react';
import { LineIcon } from '@frameer/icons';
import { reel } from '@/api/reel';
import { imageUrl } from '@/api/client';
import type { DiscoverItem, TitleDetails } from '@/api/types';
import { StateChip } from '@/components/ui/StateChip';
import { Trailer } from '@/components/ui/Trailer';
import { TitleLink } from '@/components/title/links';
import { useScores } from '@/components/title/scores';
import { minutes } from '@/lib/format';
import { addAndFollow, setWatchlist } from './actions';
import type { Placement } from './grow';
import type { ItemView } from './itemStore';
import { kindWord, plural } from './kit';
import './discover.css';

interface GrowCardProps {
  item: DiscoverItem;
  view: ItemView;
  place: Placement;
  onEnter: () => void;
  onLeave: () => void;
  onMore: (at: HTMLElement) => void;
  onClose: () => void;
}

export function GrowCard({ item, view, place, onEnter, onLeave, onMore, onClose }: GrowCardProps) {
  const [details, setDetails] = useState<TitleDetails | null>(null);
  const [playing, setPlaying] = useState(false);
  useEffect(() => {
    const ctrl = new AbortController();
    reel.titleDetails(item.kind, item.tmdb_id, ctrl.signal).then(
      (d) => setDetails(d),
      () => undefined,
    );
    return () => ctrl.abort();
  }, [item.kind, item.tmdb_id]);
  const scores = useScores(details?.imdb_id || undefined, true);
  const trailer = details?.videos?.find((v) => v.type === 'Trailer')?.key ?? (details?.extra.trailer || undefined);
  const backdrop = item.backdrop || details?.backdrop || '';

  const facts: string[] = [kindWord(item.kind)];
  if (item.year) facts.push(String(item.year));
  if (details?.kind === 'series' && details.seasons) facts.push(plural(details.seasons, 'season'));
  if (details?.kind === 'film' && details.runtime) facts.push(minutes(details.runtime * 60));
  if (details?.certification) facts.push(details.certification);
  if (item.rating > 0) facts.push(`★ ${item.rating.toFixed(1)}`);
  if (scores?.found && scores.imdb_rating > 0) facts.push(`IMDb ${scores.imdb_rating.toFixed(1)}`);
  const service = view.where?.[0]?.name;

  return (
    <div
      className="dc-grow"
      role="dialog"
      aria-label={item.title}
      style={{ left: place.left, top: place.top, width: place.width, transformOrigin: `${place.originX}px ${place.originY}px` }}
      onPointerEnter={onEnter}
      onPointerLeave={onLeave}
    >
      <div className="dc-grow-media" style={{ height: place.mediaHeight }}>
        {playing && trailer ? (
          <Trailer videoKey={trailer} title={`${item.title}: trailer`} onClose={() => setPlaying(false)} className="dc-grow-trailer" />
        ) : (
          <>
            <TitleLink kind={item.kind} tmdbId={item.tmdb_id} className="dc-grow-pic" tabIndex={-1} aria-hidden="true" onClick={onClose}>
              {backdrop && <img src={imageUrl(backdrop, 'w780')} alt="" decoding="async" />}
            </TitleLink>
            <div className="dc-grow-scrim" aria-hidden="true" />
            <div className="dc-grow-name">{item.title}</div>
            {trailer && (
              <button type="button" className="dc-grow-trailer-btn" onClick={() => setPlaying(true)} aria-label={`Play the trailer of ${item.title}`}>
                <LineIcon name="play" size={13} inherit />
                Trailer
              </button>
            )}
          </>
        )}
      </div>
      <div className="dc-grow-panel">
        <div className="dc-grow-acts">
          {view.library ? (
            <StateChip state={view.library.state} progress={view.library.progress} />
          ) : (
            <button type="button" className="dc-grow-add" disabled={view.busy} onClick={() => void addAndFollow(item)}>
              <LineIcon name="plus" size={15} inherit />
              {view.busy ? 'Adding…' : 'Add and follow'}
            </button>
          )}
          <button
            type="button"
            className="dc-grow-round"
            aria-pressed={view.watchlist}
            aria-label={view.watchlist ? 'Remove from your watchlist' : 'Add to your watchlist'}
            title={view.watchlist ? 'In your watchlist' : 'Watchlist'}
            disabled={view.busy}
            onClick={() => void setWatchlist(item, !view.watchlist)}
          >
            <LineIcon name={view.watchlist ? 'bookmark' : 'bookmarkadd'} size={15} inherit on={view.watchlist} />
          </button>
          <button type="button" className="dc-grow-round" aria-label={`More for ${item.title}`} onClick={(e) => onMore(e.currentTarget)}>
            <LineIcon name="more" size={15} inherit />
          </button>
          <span className="flex-1" />
          <TitleLink kind={item.kind} tmdbId={item.tmdb_id} className="dc-grow-details" onClick={onClose}>
            Details
          </TitleLink>
        </div>
        <div className="dc-grow-facts">{facts.join(' · ')}</div>
        {(item.reason || service) && (
          <div className="dc-grow-chips">
            {item.reason && <StateChip state="queued" label={item.reason} />}
            {service && <StateChip state="muted" label={`Streams on ${service}`} />}
          </div>
        )}
      </div>
    </div>
  );
}
