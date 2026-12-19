/**
 * @file kit.ts
 * @description Small rules Discover, Search and the library grids share: the key a TMDB title is known by
 * ("series:1399", the form /v1/discover/where takes), kind words, plurals, the classes that make a link look like
 * Frameer's Button (a link must stay a real <a> so it opens in a new tab and reads as a link), the choice chip,
 * and the scrolling ancestor an infinite list watches.
 * Used by: components/discover/*, components/search/SearchPalette, components/library/*.
 */
import type { Kind } from '@/api/types';

/** The key a TMDB title is known by across Discover: "series:1399", "film:603". */
export function itemKey(item: { kind: Kind; tmdb_id: number }): string {
  return `${item.kind}:${item.tmdb_id}`;
}

export function kindWord(kind: Kind): string {
  return kind === 'film' ? 'Film' : 'Series';
}

/** "1 film", "142 films"; "series" is its own plural. */
export function plural(n: number, one: string, many = `${one}s`): string {
  return `${n.toLocaleString('en-GB')} ${n === 1 ? one : many}`;
}

export function isKind(v: string): v is Kind {
  return v === 'series' || v === 'film';
}

/** Frameer Button's small look for links (Button itself is a <button>). Coral only on the primary action. */
const LINK_BASE =
  'inline-flex items-center justify-center gap-2 rounded-full border px-3 py-1.5 text-sm font-medium transition-colors duration-200 no-underline';
export const LINK_PRIMARY = `${LINK_BASE} border-[var(--color-button-primary-bg)] bg-[var(--color-button-primary-bg)] text-[var(--color-button-primary-text)] hover:bg-[var(--color-button-primary-bg-hover)]`;
export const LINK_SECONDARY = `${LINK_BASE} border-[var(--color-button-secondary-border)] bg-[var(--color-button-secondary-bg)] text-[var(--color-button-secondary-text)] hover:bg-[var(--color-button-secondary-bg-hover)]`;

/** A round icon-only control in the bar (search, more). Needs an aria-label where it is used. */
export const ICON_ROUND =
  'inline-grid size-9 place-items-center rounded-full text-[var(--ink-2)] transition-colors hover:bg-[var(--hover)] hover:text-[var(--ink)]';

/** A choice chip; the current one is drawn as the suite's current item (coral). */
export function chipClass(on: boolean): string {
  return `inline-flex h-8 flex-none items-center gap-1.5 whitespace-nowrap rounded-full border px-3 text-[13px] font-medium transition-colors ${
    on
      ? 'border-[var(--coral-line)] bg-[var(--coral-soft)] text-[var(--coral-ink)]'
      : 'border-[var(--line-2)] text-[var(--ink-2)] hover:bg-[var(--hover)] hover:text-[var(--ink)]'
  }`;
}

/** The nearest ancestor that scrolls vertically, or null for the page itself. */
export function scrollParent(el: Element | null): Element | null {
  let at = el?.parentElement ?? null;
  while (at) {
    const y = getComputedStyle(at).overflowY;
    if (y === 'auto' || y === 'scroll') return at;
    at = at.parentElement;
  }
  return null;
}

/** The crumb before a page that belongs to Discover (a list, the watchlist, a title's preview). */
export const DISCOVER = { label: 'Discover', href: '/discover' } as const;
