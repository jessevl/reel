/**
 * @file actions.ts
 * @description What a person can do with a title from Discover: add and follow it, keep it on the watchlist, or say
 * "Not interested". Each one calls the API, patches the title so every poster of it changes at once (itemStore), and
 * confirms with a toast; a hiding action offers Undo instead of asking first (the suite's rule). Errors become an
 * error toast with the server's sentence, which names the Settings page when a service is not set up (409).
 * Used by: DiscoverPoster (its menu), OutsideTitle, WatchlistScreen.
 */
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { DiscoverItem } from '@/api/types';
import { toast } from '@/stores/toast';
import { itemKey } from './kit';
import { patchItem } from './itemStore';

export type ItemRef = Pick<DiscoverItem, 'kind' | 'tmdb_id' | 'title' | 'year' | 'poster'>;
export type Seasons = 'all' | 'future' | 'latest';

/** Adds the title, follows it and starts the search. Resolves to the library id, or null when it failed. */
export async function addAndFollow(item: ItemRef, opts: { seasons?: Seasons; profileId?: string } = {}): Promise<string | null> {
  const key = itemKey(item);
  patchItem(key, { busy: true });
  try {
    const page = await reel.addTitle({
      kind: item.kind,
      tmdb_id: item.tmdb_id,
      seasons: item.kind === 'series' ? (opts.seasons ?? 'all') : undefined,
      profile_id: opts.profileId || undefined,
    });
    patchItem(key, { busy: false, library: { id: page.title.id, state: page.state, progress: 0 } });
    toast('Added. Searching for it now.');
    return page.title.id;
  } catch (err) {
    patchItem(key, { busy: false });
    toast.error(messageOf(err));
    return null;
  }
}

/** Adds and follows several films at once (Finish the collection's "Add the rest"), with one toast. */
export async function addAll(items: ItemRef[]): Promise<void> {
  let added = 0;
  for (const item of items) {
    const key = itemKey(item);
    patchItem(key, { busy: true });
    try {
      const page = await reel.addTitle({ kind: item.kind, tmdb_id: item.tmdb_id });
      patchItem(key, { busy: false, library: { id: page.title.id, state: page.state, progress: 0 } });
      added++;
    } catch (err) {
      patchItem(key, { busy: false });
      toast.error(`${item.title}: ${messageOf(err)}`);
    }
  }
  if (added > 0) toast(added === 1 ? 'Added. Searching for it now.' : `Added ${added} titles. Searching for them now.`);
}

export async function setWatchlist(item: ItemRef, on: boolean, opts: { quiet?: boolean } = {}): Promise<void> {
  const key = itemKey(item);
  patchItem(key, { watchlist: on, busy: true });
  try {
    if (on) await reel.addToWatchlist({ kind: item.kind, tmdb_id: item.tmdb_id, title: item.title, year: item.year, poster: item.poster });
    else await reel.removeFromWatchlist(item.kind, item.tmdb_id);
    patchItem(key, { busy: false });
    if (opts.quiet) return;
    if (on) toast('Added to your watchlist.');
    else toast('Removed from your watchlist.', { label: 'Undo', run: () => void setWatchlist(item, true, { quiet: true }) });
  } catch (err) {
    patchItem(key, { watchlist: !on, busy: false });
    toast.error(messageOf(err));
  }
}

/** Hides the title from Discover for this person, with Undo. */
export async function notInterested(item: ItemRef): Promise<void> {
  const key = itemKey(item);
  patchItem(key, { dismissed: true });
  try {
    await reel.dismiss(item.kind, item.tmdb_id);
    toast(`${item.title} won't be suggested again.`, { label: 'Undo', run: () => void showAgain(item) });
  } catch (err) {
    patchItem(key, { dismissed: false });
    toast.error(messageOf(err));
  }
}

export async function showAgain(item: ItemRef): Promise<void> {
  const key = itemKey(item);
  patchItem(key, { dismissed: false });
  try {
    await reel.undismiss(item.kind, item.tmdb_id);
  } catch (err) {
    patchItem(key, { dismissed: true });
    toast.error(messageOf(err));
  }
}
