/**
 * @file DiscoverPane.tsx
 * @description Discover's ways in. On the desktop, the section's pane (the first column of the stage card, docked or
 * floating, from the shell's SectionPane): For you, the TMDB lists, Genres, the household's streaming services, then
 * the watchlist and the followed lists as links to their own pages, and "Add a list" to Settings › Discover where
 * lists are managed. It reads and sets Discover's view itself (discoverStore), so it works from the watchlist and a
 * list's page too: picking a view there goes back to /discover. On the phone, the same views as a row of chips. Rows
 * are the suite's pane rows: the current one in coral-soft with coral ink and a hairline ring (aria-current).
 * Used by: components/shell/SectionPane (pane), DiscoverScreen (chips).
 */
import { Link, useNavigate, useRouterState } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { LineIcon } from '@frameer/icons';
import { scrollStageToTop } from '@frameer/shell';
import { paneId, useDiscover, type DiscoverView, type KindChoice } from './discoverStore';
import { chipClass } from './kit';
import { entries, useNavData, type Entry, type NavData } from './nav';

const ROW = 'icon-hv flex h-[var(--tree-row-h)] w-full min-w-0 items-center gap-[9px] rounded-[var(--radius-tree)] px-2 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const CURRENT = 'bg-[var(--coral-soft)] font-medium text-[var(--coral-ink)] shadow-[inset_0_0_0_1px_var(--coral-line)]';
const rowClass = (on: boolean) => `${ROW} ${on ? CURRENT : 'text-[var(--ink)] hover:bg-[var(--hover)]'}`;

function Kicker({ children }: { children: ReactNode }) {
  return <h3 className="m-0 px-2 pb-1 pt-3.5 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">{children}</h3>;
}

function Count({ n }: { n: number }) {
  return <span className="ml-auto text-xs tabular-nums text-[var(--ink-2)]">{n}</span>;
}

/** The pane's rows (its frame is the shell's SectionPane, its heading the frame's row from SectionPaneHeading). */
export function DiscoverPane() {
  const { view, kind, setView } = useDiscover();
  const nav = useNavData();
  const navigate = useNavigate();
  const path = useRouterState({ select: (s) => s.location.pathname });
  const onDiscover = path === '/discover';
  const current = onDiscover ? paneId(view) : null;
  const { main, services } = entries(kind, nav);
  const pick = (v: DiscoverView) => {
    setView(v);
    if (onDiscover) scrollStageToTop();
    else void navigate({ to: '/discover' });
  };
  const button = (e: Entry) => {
    const on = e.id === current;
    return (
      <li key={e.id} className="flex flex-col">
        <button type="button" aria-current={on ? 'page' : undefined} onClick={() => pick(e.view)} className={rowClass(on)}>
          <LineIcon name={e.line} size={18} className="flex-shrink-0" />
          <span className="min-w-0 flex-1 truncate">{e.label}</span>
        </button>
      </li>
    );
  };
  const link = (to: string, line: 'bookmark' | 'list' | 'plus', label: string, count?: number, params?: Record<string, string>) => {
    const on = path === to || (params?.id !== undefined && path === `/lists/${params.id}`);
    return (
      <li key={to + (params?.id ?? '')} className="flex flex-col">
        <Link to={to} params={params} aria-current={on ? 'page' : undefined} className={rowClass(on)}>
          <LineIcon name={line} size={18} className="flex-shrink-0" />
          <span className="min-w-0 flex-1 truncate">{label}</span>
          {count !== undefined && <Count n={count} />}
        </Link>
      </li>
    );
  };
  return (
    <>
      <ul className="m-0 flex list-none flex-col gap-0.5 p-0">{main.map(button)}</ul>
      {services.length > 0 && (
        <>
          <Kicker>Your services</Kicker>
          <ul className="m-0 flex list-none flex-col gap-0.5 p-0">{services.map(button)}</ul>
        </>
      )}
      <Kicker>Saved</Kicker>
      <ul className="m-0 flex list-none flex-col gap-0.5 p-0">{link('/watchlist', 'bookmark', 'Watchlist')}</ul>
      <Kicker>Lists</Kicker>
      <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
        {nav.lists.map((l) => link('/lists/$id', 'list', l.name, l.count, { id: l.id }))}
        {link('/settings/discover', 'plus', 'Add a list')}
      </ul>
    </>
  );
}

/** The same ways in as a row of chips, for the phone and a narrow window. */
export function DiscoverChips({ view, kind, nav, onPick }: { view: DiscoverView; kind: KindChoice; nav: NavData; onPick: (v: DiscoverView) => void }) {
  const current = paneId(view);
  const { main, services } = entries(kind, nav);
  return (
    <div role="group" aria-label="Discover" className="reel-chips">
      {[...main, ...services].map((e) => (
        <button key={e.id} type="button" aria-pressed={e.id === current} onClick={() => onPick(e.view)} className={chipClass(e.id === current)}>
          {e.label}
        </button>
      ))}
      <Link to="/watchlist" className={chipClass(false)}>
        <LineIcon name="bookmark" size={15} inherit />
        Watchlist
      </Link>
      {nav.lists.map((l) => (
        <Link key={l.id} to="/lists/$id" params={{ id: l.id }} className={chipClass(false)}>
          <LineIcon name="list" size={15} inherit />
          {l.name}
        </Link>
      ))}
    </div>
  );
}
