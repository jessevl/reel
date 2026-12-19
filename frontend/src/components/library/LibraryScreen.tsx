/**
 * @file LibraryScreen.tsx
 * @description The library of one kind as a grid of posters (/series, /films): filters (All, Following, Missing,
 * Downloading, Not followed, Needs a match), the sort (Title, Recently added, Year, Rating, and Next airing for
 * series), a box that filters by title, and the count in the bar ("142 series"). Each poster carries its chip
 * (cardChip). The grid reads 200 cards at a time and asks for the next 200 as its end scrolls near. An empty library
 * points to Discover. Choices are kept per kind for the
 * session, so Back from a title returns to the same grid.
 * Used by: SeriesScreen, FilmsScreen.
 */
import { useEffect } from 'react';
import { Link } from '@tanstack/react-router';
import { create } from 'zustand';
import { useIsMobile } from '@frameer/shell';
import Button from '@frameer/components/ui/Button';
import Select from '@frameer/components/ui/Select';
import { reel } from '@/api/reel';
import type { Card, Kind } from '@/api/types';
import { Page } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { Poster } from '@/components/ui/Poster';
import { LINK_PRIMARY, plural } from '@/components/discover/kit';
import { ChipChoice, ErrorState, FilterBox, MoreFoot, type Chip } from '@/components/discover/parts';
import { useDebounced, usePaged } from '@/components/discover/useLoad';
import { relativeDay } from '@/lib/format';
import { cardChip } from './cardChip';

type Filter = '' | 'following' | 'missing' | 'active' | 'unfollowed' | 'needs_match';
type Sort = 'title' | 'added' | 'year' | 'rating' | 'next';

const FILTERS: Chip<Filter>[] = [
  { id: '', label: 'All' },
  { id: 'following', label: 'Following' },
  { id: 'missing', label: 'Missing' },
  { id: 'active', label: 'Downloading' },
  { id: 'unfollowed', label: 'Not followed' },
  { id: 'needs_match', label: 'Needs a match' },
];

const SORTS: { value: Sort; label: string; only?: Kind }[] = [
  { value: 'title', label: 'Title' },
  { value: 'added', label: 'Recently added' },
  { value: 'year', label: 'Year' },
  { value: 'rating', label: 'Rating' },
  { value: 'next', label: 'Next airing', only: 'series' },
];

const PAGE = 200;

interface Choice {
  filter: Filter;
  sort: Sort;
  q: string;
}

const useChoices = create<{ byKind: Record<Kind, Choice>; set: (kind: Kind, c: Partial<Choice>) => void }>((set) => ({
  byKind: { series: { filter: '', sort: 'title', q: '' }, film: { filter: '', sort: 'title', q: '' } },
  set: (kind, c) => set((s) => ({ byKind: { ...s.byKind, [kind]: { ...s.byKind[kind], ...c } } })),
}));

const NOUN: Record<Kind, [string, string]> = { series: ['series', 'series'], film: ['film', 'films'] };

function subOf(c: Card, sort: Sort): string {
  if (sort === 'next' && c.next_air) return `Next ${relativeDay(c.next_air)}`;
  if (sort === 'rating' && c.rating > 0) return `${c.year || ''}${c.year ? ' · ' : ''}${c.rating.toFixed(1)}`;
  return c.year ? String(c.year) : '';
}

export function LibraryScreen({ kind }: { kind: Kind }) {
  const phone = useIsMobile();
  const choice = useChoices((s) => s.byKind[kind]);
  const setChoice = useChoices((s) => s.set);
  // A link may name a filter (?filter=needs_match from Settings › Library); it wins over the remembered one once.
  useEffect(() => {
    const wanted = new URLSearchParams(window.location.search).get('filter');
    const known = FILTERS.find((f) => f.id === wanted);
    if (known) setChoice(kind, { filter: known.id });
  }, [kind, setChoice]);
  const q = useDebounced(choice.q.trim(), 250);
  const [one, many] = NOUN[kind];
  const title = kind === 'series' ? 'Series' : 'Films';

  const paged = usePaged(
    `${kind}|${choice.filter}|${choice.sort}|${q}`,
    async (page) => {
      const res = await reel.titles({ kind, filter: choice.filter || undefined, sort: choice.sort, q: q || undefined, limit: PAGE, offset: page * PAGE });
      return { items: res.titles, more: (page + 1) * PAGE < res.total, total: res.total };
    },
    (c) => c.id,
  );

  const filtered = choice.filter !== '' || q !== '';
  const sort = (
    <Select
      aria-label="Sort by"
      size="sm"
      value={choice.sort}
      onChange={(v) => setChoice(kind, { sort: v as Sort })}
      options={SORTS.filter((s) => !s.only || s.only === kind).map((s) => ({ value: s.value, label: s.label }))}
    />
  );
  const box = <FilterBox value={choice.q} onChange={(v) => setChoice(kind, { q: v })} label={`Filter ${many} by title`} placeholder="Filter by title" className={phone ? 'w-full' : 'w-[200px]'} />;
  const countText = paged.total === undefined ? undefined : plural(paged.total, one, many);

  let content;
  if (paged.loading && paged.items.length === 0) content = <Loading shape="grid" />;
  else if (paged.items.length === 0 && paged.error) content = <ErrorState error={paged.error} onRetry={paged.reload} />;
  else if (paged.items.length === 0 && !filtered)
    content = (
      <Empty picture="library"
        icon={kind === 'series' ? 'monitor' : 'film'}
        title={`No ${many} yet`}
        action={
          <div className="mt-2 flex flex-wrap justify-center gap-2">
            <Link to="/discover" className={LINK_PRIMARY}>
              Find {many} in Discover
            </Link>
          </div>
        }
      >
        Add {many} from Discover, or press Ctrl K to search, and Reel finds and downloads them.
      </Empty>
    );
  else if (paged.items.length === 0)
    content = (
      <Empty picture="nothing-found"
        icon="search"
        title="Nothing matches"
        action={
          <Button variant="secondary" size="sm" onClick={() => setChoice(kind, { filter: '', q: '' })}>
            Show all {many}
          </Button>
        }
      >
        {q ? `No ${many} with “${q}” in the title under this filter.` : `No ${many} under this filter right now.`}
      </Empty>
    );
  else
    content = (
      <div className="grid gap-4">
        <div className="reel-grid">
          {paged.items.map((c) => {
            const chip = cardChip(c);
            return <Poster key={c.id} title={c.title} poster={c.poster} kind={c.kind} id={c.id} state={chip.state} progress={chip.progress} label={chip.label} sub={subOf(c, choice.sort)} />;
          })}
        </div>
        <MoreFoot hasMore={paged.hasMore} busy={paged.busy} onMore={paged.more} error={paged.error} />
      </div>
    );

  return (
    <Page
      title={title}
      count={countText}
      actions={
        phone ? undefined : (
          <>
            {box}
            {sort}
          </>
        )
      }
      statusRight={paged.items.length > 0 && paged.total !== undefined && paged.items.length < paged.total ? `Showing ${paged.items.length} of ${paged.total}` : countText}
    >
      <div className="grid gap-3">
        {phone && countText && <p className="m-0 -mt-1 text-[13px] text-[var(--ink-2)]">{countText}</p>}
        {phone && (
          <div className="flex items-center gap-2">
            {box}
            {sort}
          </div>
        )}
        <ChipChoice label="Show" chips={FILTERS} value={choice.filter} onChange={(f) => setChoice(kind, { filter: f })} />
      </div>
      {content}
    </Page>
  );
}
