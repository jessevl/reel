/**
 * @file Hero.tsx
 * @description Tonight's opening band: a greeting for the hour and the person, the one thing to watch next (the
 * last thing started, else the next episode) with its play button, a short line on what is on its way and what airs
 * soon, and beside it a wide frame of what is playing or plays next (HeroScreen), or else of what comes out next. With
 * nothing to watch, the band points at Discover instead.
 * Used by: TonightScreen.
 */
import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';
import type { Tonight } from '@/api/types';
import { PlayLink } from '@/components/title/play';
import { HeroScreen, type HeroPick } from './HeroScreen';
import { relativeDay } from '@/lib/format';
import { TitleLink } from '@/components/title/links';

function greeting(hour: number): string {
  if (hour < 5) return 'Still up';
  if (hour < 12) return 'Good morning';
  if (hour < 18) return 'Good afternoon';
  return 'Good evening';
}

function plural(n: number, one: string, many: string): string {
  return n === 1 ? `1 ${one}` : `${n} ${many}`;
}

/** "2 on their way · Pluribus airs Saturday". */
function summary(t: Tonight): string {
  const parts: string[] = [];
  const coming = t.arriving.filter((c) => c.state === 'downloading' || c.state === 'importing' || c.state === 'queued').length;
  if (coming > 0) parts.push(`${coming} on ${coming === 1 ? 'its' : 'their'} way`);
  const next = t.upcoming[0];
  if (next) parts.push(`${next.title} ${next.kind === 'film' ? 'comes out' : 'airs'} ${relativeDay(next.date).toLowerCase()}`);
  if (t.new.length > 0) parts.push(`${plural(t.new.length, 'new thing', 'new things')} in the library`);
  return parts.join(' · ');
}

function pick(t: Tonight): HeroPick | null {
  if (t.continue[0]) return { item: t.continue[0], resume: true };
  if (t.next_up[0]) return { item: t.next_up[0], resume: false };
  return null;
}

export function TonightHero({ t, name, children }: { t: Tonight; name?: string; children?: ReactNode }) {
  const hour = new Date().getHours();
  const next = pick(t);
  const line = summary(t);
  const upcoming = next ? undefined : t.upcoming[0];
  const first = name?.split(' ')[0];
  return (
    <section className="tn-hero" data-screen={next || upcoming ? 'true' : undefined} aria-labelledby="tn-hero-h">
      <div className="tn-hero-text">
        <h2 id="tn-hero-h" className="tn-hero-hello">
          {greeting(hour)}
          {first ? `, ${first}` : ''}
        </h2>
        {next ? (
          <>
            <p className="tn-hero-lead">
              {next.resume ? 'Pick up' : 'Next up'}: <b>{next.item.title}</b>
              {next.item.subtitle && next.item.kind === 'series' ? <span className="tn-hero-sub"> · {next.item.subtitle}</span> : null}
            </p>
            <div className="tn-hero-actions">
              <PlayLink fileId={next.item.file_id} episodeId={next.item.episode_id || undefined} className="tn-hero-play">
                <LineIcon name="play" size={17} inherit />
                {next.resume ? 'Resume' : 'Play'}
                {next.item.reason && <span className="tn-hero-play-note">{next.item.reason}</span>}
              </PlayLink>
              <TitleLink kind={next.item.kind} tmdbId={next.item.tmdb_id} id={next.item.title_id} className="tn-hero-more">
                Details
              </TitleLink>
            </div>
          </>
        ) : (
          <>
            <p className="tn-hero-lead">Nothing started yet. Follow a series or a film and Reel brings it home; what you watch, what arrives and what is new show up here.</p>
            <div className="tn-hero-actions">
              <Link to="/discover" className="tn-hero-play">
                <LineIcon name="sparkle" size={17} inherit />
                Discover
              </Link>
            </div>
          </>
        )}
        {line && <p className="tn-hero-line">{line}</p>}
        {children}
      </div>
      <HeroScreen pick={next} upcoming={upcoming} />
    </section>
  );
}
