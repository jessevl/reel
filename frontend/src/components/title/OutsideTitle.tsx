/**
 * @file OutsideTitle.tsx
 * @description The page of a title that is not in the library, at the same address it keeps once added
 * (/title/$kind/$tmdbId): the hero (backdrop, logo, facts, ratings, Trailer in the hero, Watchlist, Not interested),
 * the overview, the add card (which episodes to follow, the quality profile, Add and follow), the facts, which of the
 * household's services carry it, the cast (person links, See all), trailers and clips, and similar titles. A film not
 * out yet says when Reel starts looking. Adding patches the title (itemStore); the route then shows the library page.
 * Used by: TitleRoute.
 */
import { LineIcon } from '@frameer/icons';
import { useIsMobile } from '@frameer/shell';
import { Fact, Facts } from '@frameer/components/ui/Facts';
import { imageUrl } from '@/api/client';
import type { Provider, TitleDetails } from '@/api/types';
import { Page, Row } from '@/components/ui/Bar';
import { Clamp } from '@/components/ui/Clamp';
import { Shelf } from '@/components/ui/Shelf';
import { day, minutes } from '@/lib/format';
import { notInterested, setWatchlist, showAgain } from '@/components/discover/actions';
import { AddPanel } from '@/components/discover/AddPanel';
import { DiscoverPoster } from '@/components/discover/DiscoverPoster';
import { useItemView, useWhere, type ItemView } from '@/components/discover/itemStore';
import { DISCOVER, itemKey, kindWord, plural } from '@/components/discover/kit';
import { releaseNote } from '@/components/discover/model';
import { BackButton } from './BackButton';
import { HeroShell } from './HeroShell';
import { CastRow } from './People';
import { VideosRow } from './Videos';

/** "Series · 2024 · 16 · 2 seasons · 16 episodes", "Film · 2021 · 12 · 2 h 35 min". */
function factsLine(p: TitleDetails): string[] {
  const parts: string[] = [kindWord(p.kind)];
  if (p.year) parts.push(String(p.year));
  if (p.networks?.length) parts.push(p.networks.slice(0, 2).join(', '));
  if ((p.genres ?? []).length) parts.push((p.genres ?? []).slice(0, 3).join(', '));
  if (p.certification) parts.push(p.certification);
  if (p.kind === 'series') {
    if (p.seasons) parts.push(plural(p.seasons, 'season'));
  } else if (p.runtime) parts.push(minutes(p.runtime * 60));
  return parts;
}

export function OutsideTitle({ d }: { d: TitleDetails }) {
  const phone = useIsMobile();
  const view = useItemView(d);
  useWhere(d.similar ?? []);
  const similar = d.similar ?? [];
  const note = releaseNote(d);
  const trailer = d.videos?.find((v) => v.type === 'Trailer')?.key ?? (d.extra.trailer || undefined);

  const facts = (
    <Facts>
      {(d.extra.creators ?? []).length > 0 && <Fact label={d.kind === 'film' ? 'Director' : 'Created by'}>{(d.extra.creators ?? []).join(', ')}</Fact>}
      {d.date && <Fact label={d.kind === 'film' ? 'Released' : 'First aired'}>{day(d.date)}</Fact>}
      {d.kind === 'film' && d.digital_release && <Fact label="Digital release">{day(d.digital_release)}</Fact>}
      {d.kind === 'series' && d.episodes > 0 && <Fact label="Episodes">{String(d.episodes)}</Fact>}
      {d.status && <Fact label="Status">{d.status}</Fact>}
      {d.collection && <Fact label="Collection">{d.collection.name}</Fact>}
      {d.original_title && d.original_title !== d.title && <Fact label="Original title">{d.original_title}</Fact>}
    </Facts>
  );
  const about = (
    <div className="grid min-w-0 content-start gap-4">
      {d.tagline && <p className="m-0 text-[15px] italic text-[var(--ink-2)]">{d.tagline}</p>}
      {d.overview ? <Clamp text={d.overview} lines={phone ? 4 : 6} className="ti-overview" /> : <p className="m-0 text-[var(--ink-2)]">TMDB has no description of this title yet.</p>}
      {note && <p className="m-0 text-[13.5px] font-medium">{note}</p>}
      <Services d={d} />
    </div>
  );
  const rows = (
    <>
      <CastRow title={d.title} cast={d.cast ?? d.extra.cast} crew={d.crew} />
      <VideosRow videos={d.videos} title={d.title} backdrop={d.backdrop} />
      {similar.length > 0 && (
        <Row title="Similar titles" note="Recommended by TMDB">
          <Shelf label="Similar titles">
            {similar.map((it) => (
              <DiscoverPoster key={itemKey(it)} item={it} />
            ))}
          </Shelf>
        </Row>
      )}
    </>
  );
  const hero = (
    <HeroShell title={d.title} backdrop={d.backdrop} poster={d.poster} logo={d.logo} meta={factsLine(d)} rating={d.rating} votes={d.votes} imdbId={d.imdb_id} trailer={trailer}>
      <Actions d={d} view={view} />
    </HeroShell>
  );

  if (phone) {
    return (
      <div className="reel-scroll ti-phone">
        <BackButton label="Discover" href={DISCOVER.href} />
        {hero}
        <div className="reel-page ti-page">
          <AddPanel preview={d} view={view} />
          {about}
          {facts}
          {rows}
        </div>
      </div>
    );
  }
  return (
    <Page title={d.title} count={d.year ? `${kindWord(d.kind)} · ${d.year}` : kindWord(d.kind)} parent={DISCOVER} statusRight="Details from TMDB" bleed>
      {hero}
      <div className="reel-page ti-page">
        <div className="grid items-start gap-8 md:grid-cols-[minmax(0,1fr)_320px]">
          {about}
          <div className="grid gap-4">
            <AddPanel preview={d} view={view} />
            {facts}
          </div>
        </div>
        {rows}
      </div>
    </Page>
  );
}

function Actions({ d, view }: { d: TitleDetails; view: ItemView }) {
  return (
    <>
      <button type="button" className="ti-hbtn" aria-pressed={view.watchlist} disabled={view.busy} onClick={() => void setWatchlist(d, !view.watchlist)}>
        <LineIcon name={view.watchlist ? 'bookmark' : 'bookmarkadd'} size={16} inherit on={view.watchlist} />
        {view.watchlist ? 'In your watchlist' : 'Watchlist'}
      </button>
      {!view.library && (
        <button type="button" className="ti-hbtn search" onClick={() => void (view.dismissed ? showAgain(d) : notInterested(d))} aria-label={view.dismissed ? 'Hidden from Discover' : 'Not interested'}>
          <LineIcon name="hidden" size={16} inherit />
          <span className="ti-hbtn-label">{view.dismissed ? 'Hidden from Discover' : 'Not interested'}</span>
        </button>
      )}
    </>
  );
}

function ProviderChip({ pr }: { pr: Provider }) {
  return (
    <li className="inline-flex items-center gap-2 rounded-full border border-[var(--line-2)] py-1 pl-1 pr-3 text-[13px]">
      {pr.logo ? <img src={imageUrl(pr.logo, 'w92')} alt="" className="size-6 rounded-full" /> : <span className="size-6" />}
      {pr.name}
    </li>
  );
}

function Services({ d }: { d: TitleDetails }) {
  const subs = d.on_subscriptions;
  const others = (d.extra.providers ?? []).filter((pr) => !subs.some((s) => s.id === pr.id));
  if (subs.length === 0 && others.length === 0) return null;
  return (
    <section className="grid gap-2">
      {subs.length > 0 && (
        <>
          <h2 className="m-0 text-[13px] font-semibold">On your services</h2>
          <ul className="m-0 flex list-none flex-wrap gap-2 p-0">
            {subs.map((pr) => (
              <ProviderChip key={pr.id} pr={pr} />
            ))}
          </ul>
        </>
      )}
      {others.length > 0 && (
        <p className="m-0 text-[13px] text-[var(--ink-2)]">
          {subs.length > 0 ? 'Also streams on ' : 'Streams on '}
          {others.map((o) => o.name).join(', ')}.
          {d.extra.providers_link && (
            <>
              {' '}
              <a href={d.extra.providers_link} target="_blank" rel="noreferrer noopener" className="text-[var(--coral-ink)] hover:underline">
                Where to watch
              </a>
            </>
          )}
        </p>
      )}
    </section>
  );
}
