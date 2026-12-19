/**
 * @file DiscoverGrids.tsx
 * @description The bodies of Discover's views: a shelf (one row of posters with its reason and Show all; Returning
 * soon's posters say when, Popular in your household's say who, and Returning soon's Show all is the Calendar), a grid
 * of given posters, a paged TMDB list that grows as you scroll, and the genre picker. Posters here grow into the hover
 * card on a desktop with a mouse.
 *
 * A paged list with "All" reads the series list and the film list side by side and interleaves them, page by page,
 * so the grid mixes both as the shelves do; each kind stops when its own pages run out. Page one of any list resets
 * the item patches (the server's answer is fresh).
 * Used by: DiscoverScreen.
 */
import { useRef, type ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { reel } from '@/api/reel';
import type { DiscoverItem, Kind, Shelf } from '@/api/types';
import { Row } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { DiscoverPoster } from './DiscoverPoster';
import { resetPatches, useWhere } from './itemStore';
import { chipClass, itemKey, kindWord } from './kit';
import { ErrorState, MoreFoot } from './parts';
import { usePaged, useLoad } from './useLoad';
import { relativeDay } from '@/lib/format';
import { Shelf as ShelfRowBox } from '@/components/ui/Shelf';

/** "Wednesday" within the week, "In 12 days" within the month, else the date. */
function whenWord(date: string): string {
  const d = new Date(`${date.slice(0, 10)}T12:00:00`);
  const now = new Date();
  now.setHours(12, 0, 0, 0);
  const days = Math.round((d.getTime() - now.getTime()) / 86_400_000);
  if (days <= 1) return relativeDay(date);
  if (days < 7) return d.toLocaleDateString('en-GB', { weekday: 'long' });
  if (days < 45) return `In ${days} days`;
  return d.toLocaleDateString('en-GB', { day: 'numeric', month: 'long' });
}

/** "Nina", "Nina and Sam", "J, Nina and Sam". */
function names(who: string[]): string {
  if (who.length <= 1) return who[0] ?? '';
  return `${who.slice(0, -1).join(', ')} and ${who[who.length - 1]}`;
}

function posterProps(shelf: Shelf, it: DiscoverItem): { sub?: string; chip?: string; reason?: boolean } {
  if (shelf.id === 'returning' && it.when) {
    const when = whenWord(it.when);
    return { chip: when, sub: `${it.note ?? ''} · ${when.charAt(0).toLowerCase()}${when.slice(1)}` };
  }
  if (shelf.id === 'household' && it.who?.length) return { sub: `Watched by ${names(it.who)}` };
  return { reason: shelf.id === 'for-you' };
}

export function ShelfRow({ shelf, onShowAll }: { shelf: Shelf; onShowAll: () => void }) {
  const showAll =
    shelf.id === 'returning' ? (
      <Link to="/calendar" className="font-medium text-[var(--coral-ink)] hover:underline">
        Calendar
      </Link>
    ) : (
      <button type="button" onClick={onShowAll} className="font-medium text-[var(--coral-ink)] hover:underline" aria-label={`Show all of ${shelf.title}`}>
        Show all
      </button>
    );
  return (
    <Row
      title={shelf.title}
      note={
        <>
          {shelf.reason && <span className="hidden md:inline">{shelf.reason} · </span>}
          {showAll}
        </>
      }
    >
      <ShelfRowBox label={shelf.title}>
        {shelf.items.map((it) => (
          <DiscoverPoster key={itemKey(it)} item={it} grow {...posterProps(shelf, it)} />
        ))}
      </ShelfRowBox>
    </Row>
  );
}

export function ItemGrid({ items, reason, keepServices }: { items: DiscoverItem[]; reason?: boolean; keepServices?: boolean }) {
  return (
    <div className="reel-grid">
      {items.map((it) => (
        <DiscoverPoster key={itemKey(it)} item={it} reason={reason} keepServices={keepServices} grow />
      ))}
    </div>
  );
}

function interleave(lists: DiscoverItem[][]): DiscoverItem[] {
  const out: DiscoverItem[] = [];
  const n = Math.max(0, ...lists.map((l) => l.length));
  for (let i = 0; i < n; i++) for (const l of lists) if (i < l.length) out.push(l[i]);
  return out;
}

/** A paged TMDB list (trending, popular, top_rated, upcoming, on_the_air, genre-<id>, provider-<id>). */
export function ListGrid({ name, kinds, empty }: { name: string; kinds: Kind[]; empty?: ReactNode }) {
  const key = `${name}|${kinds.join(',')}`;
  // Pages each kind has, as TMDB last said: a kind whose pages ran out is not asked again.
  const pagesOf = useRef<Record<string, number>>({});
  const paged = usePaged(
    key,
    async (page) => {
      const ask = kinds.filter((k) => page === 0 || page < (pagesOf.current[`${key}|${k}`] ?? 0));
      const res = await Promise.all(ask.map((k) => reel.discoverList(name, k, page + 1)));
      ask.forEach((k, i) => (pagesOf.current[`${key}|${k}`] = res[i].total_pages));
      if (page === 0) resetPatches();
      return { items: interleave(res.map((r) => r.items)), more: ask.some((k) => page + 1 < (pagesOf.current[`${key}|${k}`] ?? 0)) };
    },
    itemKey,
  );
  useWhere(paged.items);

  if (paged.loading) return <Loading shape="grid" />;
  if (paged.items.length === 0 && paged.error) return <ErrorState error={paged.error} onRetry={paged.reload} />;
  if (paged.items.length === 0) return <>{empty ?? <Empty picture="nothing-found" icon="search" title="Nothing here">TMDB has no titles on this list right now.</Empty>}</>;
  return (
    <div className="grid gap-4">
      <ItemGrid items={paged.items} keepServices={name.startsWith('provider-')} />
      <MoreFoot hasMore={paged.hasMore} busy={paged.busy} onMore={paged.more} error={paged.error} />
    </div>
  );
}

/** TMDB's genres for each kind shown; picking one opens its list (genre ids belong to one kind). */
export function GenresView({ kinds, onPick }: { kinds: Kind[]; onPick: (kind: Kind, genre: { id: number; name: string }) => void }) {
  const genres = useLoad(`genres:${kinds.join(',')}`, () => Promise.all(kinds.map((k) => reel.genres(k).then((g) => ({ kind: k, genres: g.genres })))));
  if (genres.loading) return <Loading />;
  if (genres.error || !genres.data) return <ErrorState error={genres.error} onRetry={genres.reload} />;
  return (
    <>
      {genres.data.map((g) => (
        <Row key={g.kind} title={`${kindWord(g.kind)} genres`}>
          <div className="flex flex-wrap gap-2">
            {g.genres.map((genre) => (
              <button key={genre.id} type="button" onClick={() => onPick(g.kind, genre)} className={chipClass(false)}>
                {genre.name}
              </button>
            ))}
          </div>
        </Row>
      ))}
    </>
  );
}
