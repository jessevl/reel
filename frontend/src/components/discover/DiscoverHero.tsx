/**
 * @file DiscoverHero.tsx
 * @description The billboard at the top of For you: the first For-you picks with a backdrop, one at a time. The
 * backdrop drifts slowly (still with reduced motion), with the reason ("Like Andor"), the logo or name, the facts and
 * Add and follow, Watchlist and Details; dots move between the picks, and the next one comes every 9 s unless the
 * pointer or focus is on the billboard. It never plays a trailer: those play only on a title's page or a hover card,
 * when someone presses Trailer.
 * Used by: DiscoverScreen.
 */
import { useEffect, useState } from 'react';
import { LineIcon } from '@frameer/icons';
import { reel } from '@/api/reel';
import { imageUrl } from '@/api/client';
import type { DiscoverItem, TitleDetails } from '@/api/types';
import { TitleLink } from '@/components/title/links';
import { addAndFollow, setWatchlist } from './actions';
import { useItemView } from './itemStore';
import { itemKey, kindWord, plural } from './kit';
import '@/components/title/title.css';
import './discover.css';

const EVERY = 9000;

export function DiscoverHero({ items }: { items: DiscoverItem[] }) {
  const picks = items.filter((it) => it.backdrop && !it.library).slice(0, 5);
  const [at, setAt] = useState(0);
  const [held, setHeld] = useState(false);
  const n = picks.length;
  useEffect(() => {
    if (held || n < 2) return;
    const t = window.setTimeout(() => setAt((i) => (i + 1) % n), EVERY);
    return () => window.clearTimeout(t);
  }, [at, held, n]);
  if (n === 0) return null;
  const item = picks[at % n];
  return (
    <section
      className="dc-hero"
      aria-roledescription="carousel"
      aria-label="Picked for you"
      onPointerEnter={() => setHeld(true)}
      onPointerLeave={() => setHeld(false)}
      onFocus={() => setHeld(true)}
      onBlur={(e) => !e.currentTarget.contains(e.relatedTarget as Node | null) && setHeld(false)}
    >
      <Pick key={itemKey(item)} item={item} />
      {n > 1 && (
        <div className="dc-hero-dots" role="group" aria-label="Picks">
          {picks.map((p, i) => (
            <button key={itemKey(p)} type="button" aria-label={p.title} aria-current={i === at % n} className="dc-hero-dot" onClick={() => setAt(i)} />
          ))}
        </div>
      )}
    </section>
  );
}

function Pick({ item }: { item: DiscoverItem }) {
  const view = useItemView(item);
  const [details, setDetails] = useState<TitleDetails | null>(null);
  const [logoFailed, setLogoFailed] = useState(false);
  useEffect(() => {
    const ctrl = new AbortController();
    reel.titleDetails(item.kind, item.tmdb_id, ctrl.signal).then(
      (d) => setDetails(d),
      () => undefined,
    );
    return () => ctrl.abort();
  }, [item.kind, item.tmdb_id]);
  const facts = [kindWord(item.kind)];
  if (item.year) facts.push(String(item.year));
  if (details?.genres?.length) facts.push(details.genres.slice(0, 2).join(', '));
  if (details?.kind === 'series' && details.seasons) facts.push(plural(details.seasons, 'season'));
  if (item.rating > 0) facts.push(`★ ${item.rating.toFixed(1)}`);
  const logo = details?.logo && !logoFailed ? imageUrl(details.logo, 'w500') : '';
  return (
    <div className="dc-hero-pick">
      <img className="dc-hero-pic" src={imageUrl(item.backdrop, 'w1280')} alt="" decoding="async" />
      <div className="dc-hero-scrim" aria-hidden="true" />
      <div className="dc-hero-body">
        {item.reason && (
          <span className="dc-hero-reason">
            <LineIcon name="sparkle" size={13} inherit />
            {item.reason}
          </span>
        )}
        {logo ? (
          <h2 className="dc-hero-logo">
            <img src={logo} alt={item.title} onError={() => setLogoFailed(true)} />
          </h2>
        ) : (
          <h2 className="dc-hero-title">{item.title}</h2>
        )}
        <p className="dc-hero-facts">{facts.join(' · ')}</p>
        <div className="dc-hero-acts">
          {view.library ? null : (
            <button type="button" className="ti-hbtn primary" disabled={view.busy} onClick={() => void addAndFollow(item)}>
              <LineIcon name="plus" size={16} inherit />
              {view.busy ? 'Adding…' : 'Add and follow'}
            </button>
          )}
          <button type="button" className="ti-hbtn" aria-pressed={view.watchlist} disabled={view.busy} onClick={() => void setWatchlist(item, !view.watchlist)}>
            <LineIcon name={view.watchlist ? 'bookmark' : 'bookmarkadd'} size={16} inherit on={view.watchlist} />
            {view.watchlist ? 'In your watchlist' : 'Watchlist'}
          </button>
          <TitleLink kind={item.kind} tmdbId={item.tmdb_id} className="ti-hbtn">
            <LineIcon name="chevronright" size={16} inherit />
            Details
          </TitleLink>
        </div>
      </div>
    </div>
  );
}
