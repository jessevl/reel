/**
 * @file Lists.tsx
 * @description Tonight's two lists. Arriving: titles with something on its way or still wanted (library cards), each
 * a link to its page with the state chip and, while downloading, the coral meter. Coming this week: what airs or is
 * released in the next seven days, by day, each a link to its title.
 * Used by: TonightScreen.
 */
import type { CalendarItem, Card } from '@/api/types';
import { Picture } from '@/components/ui/Picture';
import { StateChip } from '@/components/ui/StateChip';
import { day, relativeDay } from '@/lib/format';
import { TitleLink } from '@/components/title/links';

function plural(n: number, one: string, many: string): string {
  return n === 1 ? `1 ${one}` : `${n} ${many}`;
}

/** What a card's second line says about where it is. */
function arrivingLine(c: Card): string {
  const series = c.kind === 'series';
  switch (c.state) {
    case 'downloading':
      return series && c.active > 1 ? `${plural(c.active, 'download', 'downloads')} running` : 'Downloading';
    case 'importing':
      return 'Moving into the library';
    case 'queued':
      return 'Waiting in SABnzbd';
    case 'wanted':
      return series ? `${plural(c.missing, 'episode', 'episodes')} not found yet · Reel keeps looking` : 'Not found yet · Reel keeps looking';
    default:
      return c.next_air ? `Next episode ${relativeDay(c.next_air).toLowerCase()}` : series ? `${c.have} of ${c.aired} on disk` : '';
  }
}

export function ArrivingList({ cards }: { cards: Card[] }) {
  return (
    <ul className="reel-list tn-list">
      {cards.map((c) => (
        <li key={c.id}>
          <TitleLink kind={c.kind} tmdbId={c.tmdb_id} id={c.id} className="tn-arr">
            <Picture path={c.backdrop || c.poster} size="w300" shape="wide" alt="" fallback=" " className="tn-thumb" />
            <div className="min-w-0">
              <div className="tn-row-title">{c.title}</div>
              <div className="tn-row-line">{arrivingLine(c)}</div>
              {c.state === 'downloading' && c.progress > 0 && (
                <div className="reel-meter tn-meter" role="progressbar" aria-label={`Download of ${c.title}`} aria-valuenow={Math.round(c.progress)} aria-valuemin={0} aria-valuemax={100}>
                  <i style={{ width: `${Math.min(100, c.progress)}%` }} />
                </div>
              )}
            </div>
            <StateChip state={c.state} progress={c.progress} />
          </TitleLink>
        </li>
      ))}
    </ul>
  );
}

function upcomingLine(i: CalendarItem): string {
  if (i.kind === 'film') return i.release === 'cinema' ? 'In cinemas' : 'Digital release';
  return [i.code, i.name].filter(Boolean).join(' · ');
}

export function UpcomingList({ items }: { items: CalendarItem[] }) {
  return (
    <ul className="reel-list tn-list">
      {items.map((i) => {
        const rel = relativeDay(i.date);
        return (
          <li key={`${i.date}-${i.title_id}-${i.episode_id ?? i.release ?? ''}`}>
            <TitleLink kind={i.kind === 'film' ? 'film' : 'series'} tmdbId={i.tmdb_id} id={i.title_id} className="tn-up">
              <span className="tn-up-day">
                <b>{rel === 'Today' || rel === 'Tomorrow' ? rel : day(i.date).split(' ')[0]}</b>
                <span>{day(i.date).split(' ').slice(1).join(' ')}</span>
              </span>
              <Picture path={i.poster} size="w154" alt="" fallback=" " className="tn-up-poster" />
              <div className="min-w-0">
                <div className="tn-row-title">{i.title}</div>
                <div className="tn-row-line">{upcomingLine(i)}</div>
              </div>
              <StateChip state={i.state} />
            </TitleLink>
          </li>
        );
      })}
    </ul>
  );
}
