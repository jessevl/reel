/**
 * @file parts.tsx
 * @description Pieces the Discover and library screens share: the error state (a 409 means a service is not set up,
 * and the server's sentence says where, so it gets a link to Settings instead of Try again), a row of choice chips
 * (the phone's replacement for the pane, and the library filters; the current chip is coral, as the current item is
 * everywhere in the suite), the grid's "More" foot that also loads by itself when it scrolls into view, and a title
 * filter box.
 * Used by: DiscoverScreen, TitleRoute, WatchlistScreen, ListScreen, library/LibraryScreen.
 */
import { Link } from '@tanstack/react-router';
import { useEffect, useRef, type ReactNode } from 'react';
import { LineIcon, type LineName } from '@frameer/icons';
import Button from '@frameer/components/ui/Button';
import { Spinner } from '@frameer/components/ui/Spinner';
import { ApiError, messageOf } from '@/api/client';
import { Empty } from '@/components/ui/Empty';
import { LINK_SECONDARY, chipClass, scrollParent } from './kit';

export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  if (error instanceof ApiError && error.status === 409) {
    return (
      <Empty picture="locked"
        icon="settings"
        title="This needs setting up first"
        action={
          <Link to="/settings" className={`${LINK_SECONDARY} mt-2`}>
            Open Settings
          </Link>
        }
      >
        {error.message}
      </Empty>
    );
  }
  if (error instanceof ApiError && error.status === 404) {
    return <Empty picture="nothing-found" icon="search" title="Not found">This title or list does not exist (any more).</Empty>;
  }
  return (
    <Empty picture="error"
      icon="alert"
      title="Could not load this"
      action={
        onRetry && (
          <Button variant="secondary" size="sm" onClick={onRetry}>
            Try again
          </Button>
        )
      }
    >
      {messageOf(error)}
    </Empty>
  );
}

export interface Chip<T extends string> {
  id: T;
  label: string;
  line?: LineName;
  count?: number;
}

/** A row of exclusive choices as chips that scrolls sideways when it does not fit. */
export function ChipChoice<T extends string>({ label, chips, value, onChange, after }: { label: string; chips: Chip<T>[]; value: T; onChange: (id: T) => void; after?: ReactNode }) {
  return (
    <div role="group" aria-label={label} className="reel-chips">
      {chips.map((c) => (
        <button
          key={c.id}
          type="button"
          aria-pressed={c.id === value}
          onClick={() => onChange(c.id)}
          className={chipClass(c.id === value)}
        >
          {c.line && <LineIcon name={c.line} size={15} inherit />}
          {c.label}
          {c.count !== undefined && <span className="reel-mono text-[11.5px] opacity-70">{c.count}</span>}
        </button>
      ))}
      {after}
    </div>
  );
}

/**
 * The foot of a growing grid: loads the next page when it comes within 600 px of view (watching the grid's own
 * scrolling ancestor, since the stage scrolls, not the window), with a real More button for keyboards and for when
 * the observer is not there.
 */
export function MoreFoot({ hasMore, busy, onMore, error }: { hasMore: boolean; busy: boolean; onMore: () => void; error?: unknown }) {
  const ref = useRef<HTMLDivElement>(null);
  const moreRef = useRef(onMore);
  useEffect(() => {
    moreRef.current = onMore;
  });
  useEffect(() => {
    const el = ref.current;
    if (!el || !hasMore || typeof IntersectionObserver === 'undefined') return;
    const io = new IntersectionObserver((entries) => entries.some((e) => e.isIntersecting) && moreRef.current(), {
      root: scrollParent(el),
      rootMargin: '600px 0px',
    });
    io.observe(el);
    return () => io.disconnect();
  }, [hasMore]);

  if (!hasMore && !error) return null;
  return (
    <div ref={ref} className="flex min-h-12 items-center justify-center gap-3 py-2">
      {error !== undefined && error !== null && <span className="text-[13px] text-[var(--reel-bad)]">{messageOf(error)}</span>}
      {busy ? (
        <Spinner size={20} label="Loading more" />
      ) : (
        hasMore && (
          <Button variant="secondary" size="sm" onClick={onMore}>
            More
          </Button>
        )
      )}
    </div>
  );
}

/** A small search field that filters a list by title as you type. */
export function FilterBox({ value, onChange, label, placeholder, className = '' }: { value: string; onChange: (v: string) => void; label: string; placeholder: string; className?: string }) {
  return (
    <label className={`relative flex h-8 items-center ${className}`}>
      <span className="sr-only">{label}</span>
      <LineIcon name="search" size={15} className="pointer-events-none absolute left-2.5 text-[var(--ink-3)]" />
      <input
        type="search"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && value) {
            e.preventDefault();
            onChange('');
          }
        }}
        placeholder={placeholder}
        className="h-8 w-full rounded-full border border-[var(--line-2)] bg-[var(--paper)] pl-8 pr-3 text-[13px] text-[var(--ink)] outline-none placeholder:text-[var(--ink-3)] focus:border-[var(--coral-line)]"
      />
    </label>
  );
}
