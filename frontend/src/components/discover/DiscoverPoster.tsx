/**
 * @file DiscoverPoster.tsx
 * @description A TMDB title as a poster with its quick actions. The chip says, in this order: the state in the
 * library (Available, Wanted, 41%), else the household's service that carries it ("On Netflix"), else "In watchlist".
 * The actions (Add and follow, watchlist, Not interested) open from a "…" button that shows on hover or focus on the
 * desktop and always on touch screens, from a right click, a long press or Shift+F10 (Frameer's useContextMenu).
 * A title marked Not interested, or carried by a service when the household hides those, is not drawn at all.
 * In Discover's shelves and grids (`grow`), a desktop with a mouse also grows the poster into a hover card
 * (useHoverCard, GrowCard) after 400 ms, or when it is reached with the keyboard.
 * Used by: DiscoverScreen, OutsideTitle (similar titles), PersonScreen, DiscoverHero, WatchlistScreen, ListScreen.
 */
import type { ReactNode } from 'react';
import { LineIcon } from '@frameer/icons';
import { useContextMenu, type ContextMenuItem } from '@frameer/components/ui/ContextMenu';
import type { DiscoverItem } from '@/api/types';
import { Poster } from '@/components/ui/Poster';
import { useOpenTitle } from '@/components/title/openTitle';
import { addAndFollow, notInterested, setWatchlist } from './actions';
import { useItemView, type ItemView } from './itemStore';
import { useHoverCard } from './useHoverCard';
import { chipOf, subOf } from './model';

interface DiscoverPosterProps {
  item: DiscoverItem;
  /** The line under the title; by default "Series · 2023 · 8.1", or the reason when `reason` is set. */
  sub?: ReactNode;
  /** Show the item's reason ("Like Severance") under the title. */
  reason?: boolean;
  /** The watchlist's own grid: Add and Remove buttons under the poster, and the poster leaves when removed. */
  watchlist?: boolean;
  /** Draw it even when the household hides what its services carry (a service's own list). */
  keepServices?: boolean;
  /** Grow into the hover card on a desktop with a mouse (Discover's shelves and grids). */
  grow?: boolean;
  /** A chip of the row's own ("In 12 days") instead of the library state. */
  chip?: string;
}

export function DiscoverPoster({ item, sub, reason, watchlist, keepServices, grow, chip: ownChip }: DiscoverPosterProps) {
  const view = useItemView(item);
  const openTitle = useOpenTitle();
  const menu = useContextMenu(() => menuItems(item, view, () => openTitle({ kind: item.kind, tmdbId: item.tmdb_id })), {
    label: `Actions for ${item.title}`,
  });

  const hover = useHoverCard(item, view, !!grow, (at) => menu.open(at));

  if (view.dismissed || (view.hiddenByService && !keepServices) || (watchlist && !view.watchlist)) return null;

  // On the watchlist itself, "In watchlist" says nothing.
  const base = chipOf(view);
  const chip = ownChip ? { state: 'airs' as const, label: ownChip } : watchlist && base.label === 'In watchlist' ? {} : base;
  return (
    <div className={`group relative min-w-0 rounded-[var(--reel-poster-radius)]${menu.isOpen ? ' ring-2 ring-[var(--coral-line)] ring-offset-4 ring-offset-[var(--paper)]' : ''}`} {...menu.triggerProps} {...hover.bind}>
      <Poster
        title={item.title}
        poster={item.poster}
        kind={item.kind}
        id={view.library?.id}
        tmdbId={item.tmdb_id}
        state={chip.state}
        progress={chip.progress}
        label={chip.label}
        sub={sub ?? (reason && item.reason ? item.reason : subOf(item))}
      />
      <button
        type="button"
        aria-label={`Actions for ${item.title}`}
        aria-haspopup="menu"
        aria-expanded={menu.isOpen}
        onClick={(e) => menu.open(e.currentTarget)}
        className="absolute right-1.5 top-1.5 grid size-8 place-items-center rounded-full bg-black/55 text-white opacity-0 backdrop-blur-sm transition-opacity group-hover:opacity-100 focus-visible:opacity-100 pointer-coarse:opacity-100 aria-expanded:opacity-100"
      >
        <LineIcon name="more" size={18} inherit />
      </button>
      {watchlist && (
        <div className="mt-2 flex items-center gap-1.5">
          {!view.library ? (
            <button
              type="button"
              disabled={view.busy}
              onClick={() => void addAndFollow(item)}
              className="inline-flex h-8 flex-1 items-center justify-center gap-1 rounded-full bg-[var(--color-button-primary-bg)] px-3 text-[12.5px] font-semibold text-[var(--color-button-primary-text)] hover:bg-[var(--color-button-primary-bg-hover)] disabled:opacity-60"
            >
              <LineIcon name="plus" size={15} inherit />
              Add
            </button>
          ) : (
            <span className="flex-1 truncate text-[12.5px] text-[var(--ink-2)]">In your library</span>
          )}
          <button
            type="button"
            disabled={view.busy}
            onClick={() => void setWatchlist(item, false)}
            aria-label={`Remove ${item.title} from your watchlist`}
            title="Remove from watchlist"
            className="grid size-8 flex-none place-items-center rounded-full border border-[var(--line-2)] text-[var(--ink-2)] hover:bg-[var(--hover)] hover:text-[var(--ink)] disabled:opacity-60"
          >
            <LineIcon name="close" size={15} inherit />
          </button>
        </div>
      )}
      {menu.menu}
      {hover.card}
    </div>
  );
}

function menuItems(item: DiscoverItem, view: ItemView, open: () => void): ContextMenuItem[] {
  const items: ContextMenuItem[] = [];
  const lib = view.library;
  if (lib) items.push({ id: 'open', label: 'Open in your library', line: 'open', onClick: open });
  else items.push({ id: 'add', label: 'Add and follow', line: 'plus', disabled: view.busy, onClick: () => void addAndFollow(item) });
  items.push(
    view.watchlist
      ? { id: 'watchlist', label: 'Remove from watchlist', line: 'bookmark', disabled: view.busy, onClick: () => void setWatchlist(item, false) }
      : { id: 'watchlist', label: 'Add to watchlist', line: 'bookmarkadd', disabled: view.busy, onClick: () => void setWatchlist(item, true) },
  );
  if (!lib) items.push({ id: 'dismiss', label: 'Not interested', line: 'hidden', divider: true, onClick: () => void notInterested(item) });
  return items;
}
