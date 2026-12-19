/**
 * @file WatchlistScreen.tsx
 * @description The signed-in person's watchlist (/watchlist): titles they want to remember, newest first, each with
 * Add (when it is not in the library yet) and Remove under the poster. Remove takes effect at once and offers Undo;
 * the poster leaves the grid and the count follows.
 * Used by: routes/_app.watchlist.
 */
import { Link } from '@tanstack/react-router';
import { reel } from '@/api/reel';
import { Page } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { DiscoverPoster } from './DiscoverPoster';
import { resetPatches, useItems, useWhere } from './itemStore';
import { LINK_SECONDARY, itemKey, plural, DISCOVER } from './kit';
import { ErrorState } from './parts';
import { useLoad } from './useLoad';

export function WatchlistScreen() {
  const list = useLoad('watchlist', async () => {
    const res = await reel.watchlist();
    resetPatches();
    return res.items ?? [];
  });
  const items = list.data;
  useWhere(items);
  // Titles removed here (or anywhere) since the list loaded no longer count.
  const shown = useItems((s) => (items ?? []).filter((it) => s.patches[itemKey(it)]?.watchlist !== false).length);

  let content;
  if (list.loading && !items) content = <Loading shape="grid" />;
  else if (!items) content = <ErrorState error={list.error} onRetry={list.reload} />;
  else if (shown === 0)
    content = (
      <Empty picture="watchlist"
        icon="bookmark"
        title="Your watchlist is empty"
        action={
          <Link to="/discover" className={LINK_SECONDARY}>
            Go to Discover
          </Link>
        }
      >
        Keep titles here for later: choose Add to watchlist on any poster in Discover or on a title&rsquo;s page.
      </Empty>
    );
  else
    content = (
      <div className="reel-grid">
        {items.map((it) => (
          <DiscoverPoster key={itemKey(it)} item={it} watchlist keepServices />
        ))}
      </div>
    );

  return (
    <Page title="Watchlist" count={items ? plural(shown, 'title') : undefined} parent={DISCOVER} statusRight="Only you see your watchlist">
      {content}
    </Page>
  );
}
