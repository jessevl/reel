/**
 * @file DiscoverScreen.tsx
 * @description Discover (/discover): titles the household does not have yet, each poster saying where it stands in
 * the library. For you opens with a billboard of the first picks (DiscoverHero, never a trailer), then the server's
 * shelves (Returning soon, For you with its reasons, Finish the collection, Popular in your household, Hidden gems, By
 * decade, Because you watched X, trending, popular in the region, coming soon, top rated); every shelf opens in full with Show all (a paged list where the
 * server has one, else the shelf's own posters). The shell's pane (DiscoverPane; chips on the phone) switches
 * between For you, the lists, genres and the household's services; All / Series / Films narrows every view.
 * On the desktop the breadcrumb is "Discover › the view" (For you too), the view alone while the pane docks.
 * The shelves stay loaded while other views are open, so going back to For you is instant.
 * Used by: routes/_app.discover.
 */
import { useRef } from 'react';
import { LineIcon } from '@frameer/icons';
import { useIsMobile } from '@frameer/shell';
import { openSearch } from '@/components/search/searchStore';
import { Segmented } from '@frameer/components/ui/Segmented';
import { reel } from '@/api/reel';
import type { Kind, Shelf } from '@/api/types';
import { Page } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { DiscoverChips } from './DiscoverPane';
import { useNavData } from './nav';
import { GenresView, ItemGrid, ListGrid, ShelfRow } from './DiscoverGrids';
import { DiscoverHero } from './DiscoverHero';
import { CollectionsRow, DecadesRow } from './DiscoverRows';
import { LISTS, SHELF_LISTS, useDiscover, viewTitle, type DiscoverView, type KindChoice } from './discoverStore';
import { resetPatches, useWhere } from './itemStore';
import { DISCOVER, ICON_ROUND, LINK_SECONDARY, itemKey, kindWord, plural, scrollParent } from './kit';
import { ErrorState } from './parts';
import { useLoad } from './useLoad';

const KINDS = [
  { id: 'all', label: 'All' },
  { id: 'series', label: 'Series' },
  { id: 'film', label: 'Films' },
] as const;

/** The kinds a view reads: pinned by the view, by the list (On the air is series only), or the switch. */
function kindsOf(view: DiscoverView, kind: KindChoice): Kind[] {
  if (view.id === 'list') {
    const pinned = view.kind ?? LISTS.find((l) => l.name === view.name)?.only;
    if (pinned) return [pinned];
  }
  return kind === 'all' ? ['series', 'film'] : [kind];
}

export function DiscoverScreen() {
  const phone = useIsMobile();
  const { view, kind, setView, setKind } = useDiscover();
  const nav = useNavData();
  const body = useRef<HTMLDivElement>(null);
  const shelves = useLoad(`shelves:${kind}`, async () => {
    const res = await reel.discover(kind);
    resetPatches();
    return res;
  });
  useWhere(shelves.data?.shelves.flatMap((s) => s.items));

  const go = (v: DiscoverView) => {
    setView(v);
    scrollParent(body.current)?.scrollTo({ top: 0 });
  };
  const showAll = (shelf: Shelf) => {
    const list = SHELF_LISTS[shelf.id];
    if (list) go({ id: 'list', name: list.name, title: shelf.title, note: shelf.reason, kind: list.kind });
    else go({ id: 'shelf', shelfId: shelf.id, title: shelf.title, note: shelf.reason });
  };

  const genreList = view.id === 'list' && view.name.startsWith('genre-');
  const kinds = kindsOf(view, kind);
  const shownKind: KindChoice = kinds.length === 1 ? kinds[0] : 'all';
  const title = viewTitle(view);
  const note = view.id === 'for-you' ? 'From what you watched lately' : view.id === 'genres' ? 'Popular titles by genre' : view.note;

  let count: string | undefined;
  if (view.id === 'for-you' && shelves.data) count = plural(new Set(shelves.data.shelves.flatMap((s) => s.items.map(itemKey))).size, 'title');
  const shelf = view.id === 'shelf' ? shelves.data?.shelves.find((s) => s.id === view.shelfId) : undefined;
  if (shelf) count = plural(shelf.items.length, 'title');

  const kindSwitch = genreList ? (
    <span className="text-[13px] text-[var(--ink-2)]">{kindWord(kinds[0])}</span>
  ) : (
    <Segmented label="Show" options={KINDS} value={shownKind} onChange={setKind} />
  );
  const search = (
    <button type="button" onClick={() => openSearch()} className={ICON_ROUND} aria-label="Search">
      <LineIcon name="search" size={19} inherit />
    </button>
  );

  let content;
  if (view.id === 'for-you') {
    if (shelves.loading && !shelves.data) content = <Loading shape="shelves" />;
    else if (shelves.error && !shelves.data) content = <ErrorState error={shelves.error} onRetry={shelves.reload} />;
    else if (!shelves.data || shelves.data.shelves.length === 0)
      content = (
        <Empty picture="discover" icon="sparkle" title="Nothing to suggest yet">
          Suggestions grow from what you watch. Try Trending or Genres in the meantime.
        </Empty>
      );
    else {
      const forYou = shelves.data.shelves.find((s) => s.id === 'for-you');
      content = (
        <>
          {forYou && <DiscoverHero items={forYou.items} />}
          {shelves.data.shelves.map((s) =>
            s.type === 'collections' ? (
              <CollectionsRow key={s.id} shelf={s} />
            ) : s.type === 'decades' ? (
              <DecadesRow key={s.id} shelf={s} onPick={(d) => go({ id: 'list', name: `decade-${d.year}`, title: d.label, note: 'The best rated of the decade' })} />
            ) : (
              <ShelfRow key={s.id} shelf={s} onShowAll={() => showAll(s)} />
            ),
          )}
        </>
      );
    }
  } else if (view.id === 'shelf') {
    content = shelf ? (
      <ItemGrid items={shelf.items} reason={shelf.id === 'for-you'} />
    ) : shelves.loading ? (
      <Loading />
    ) : (
      <Empty picture="discover" icon="sparkle" title="This row is gone" action={<button type="button" className={LINK_SECONDARY} onClick={() => go({ id: 'for-you' })}>Back to For you</button>}>
        It is not among the suggestions for this choice any more.
      </Empty>
    );
  } else if (view.id === 'genres') {
    content = <GenresView kinds={kinds} onPick={(k, g) => go({ id: 'list', name: `genre-${g.id}`, title: g.name, note: `${kindWord(k)}, most popular first`, kind: k })} />;
  } else {
    content = <ListGrid key={`${view.name}|${kinds.join(',')}`} name={view.name} kinds={kinds} />;
  }

  const head = (
    <>
      {phone && <DiscoverChips view={view} kind={kind} nav={nav} onPick={go} />}
      {phone && <div className="flex">{kindSwitch}</div>}
      {phone && view.id !== 'for-you' && (
        <div>
          <h2 className="m-0 text-[17px] font-semibold">{title}</h2>
          {note && <p className="m-0 text-[13px] text-[var(--ink-2)]">{note}</p>}
        </div>
      )}
    </>
  );

  return (
    <Page
      title={phone ? 'Discover' : title}
      parent={phone ? undefined : DISCOVER}
      count={count}
      actions={
        phone ? undefined : (
          <>
            {kindSwitch}
            {search}
          </>
        )
      }
      statusRight={note}
    >
      <div ref={body} className="contents">
        {head}
        {content}
      </div>
    </Page>
  );
}
