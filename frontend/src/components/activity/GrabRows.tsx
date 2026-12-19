/**
 * @file GrabRows.tsx
 * @description The three kinds of download row in Activity, in the plan's "Arriving" style (thumb, two lines, chip,
 * figure): a grab on its way (release in mono, quality, indexer, the coral meter with %, size and time left), a grab
 * that needs a person (the reason in a sentence and the buttons that resolve it; earlier failures of the same title
 * and episodes fold into it and are dismissed with it), and a finished one (imported,
 * failed or removed).
 *
 * Rules: rows only draw and call back; ActivityScreen does the request, the toast and the refresh, so the rules for
 * what happens after an action live in one place. Removing a download cannot be undone (SABnzbd deletes its files), so
 * the two Remove actions sit in the row's menu (the … button, a right click, a long press or Shift+F10), not as bare
 * buttons a stray click could hit. The title is always a real link to its page, where a release can be picked by hand.
 * Used by: ActivityScreen.
 */
import { Link, useNavigate } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';
import { Button, useContextMenu, type ContextMenuItem } from '@frameer/components';
import type { GrabView } from '@/api/types';
import { Picture } from '@/components/ui/Picture';
import { StateChip } from '@/components/ui/StateChip';
import { ago, bytes, eta, stamp } from '@/lib/format';
import { fullTime, grabName } from './words';

export interface GrabActions {
  remove: (g: GrabView, findAnother: boolean) => void;
  retry: (g: GrabView) => void;
  /** A stalled download gets another 24 hours: its clock restarts. */
  keepWaiting: (g: GrabView) => void;
  /** Dismisses the failure and the older failures of the same title shown with it. */
  dismiss: (g: GrabView, older?: GrabView[]) => void;
}

const ROW = 'flex items-start gap-3 px-3.5 py-2.5';
const TITLE = 'min-w-0 truncate font-[560] text-[14px] text-[var(--ink)] underline-offset-2 hover:underline';
const SUB = 'text-[12.5px] text-[var(--ink-2)]';
const GHOST_LINK =
  'inline-flex items-center gap-1.5 rounded-full border border-transparent px-3 py-1.5 text-sm font-medium text-[var(--ink-2)] hover:border-[var(--line-2)] hover:bg-[var(--hover)] hover:text-[var(--ink)]';

function Thumb({ poster }: { poster: string }) {
  return (
    <div className="w-[40px] flex-none">
      <Picture path={poster} size="w92" alt="" fallback="" />
    </div>
  );
}

function TitleLink({ g }: { g: GrabView }) {
  const name = grabName(g);
  if (!g.title_id) return <span className={TITLE}>{name}</span>;
  return (
    <Link to="/title/$id" params={{ id: g.title_id }} className={TITLE}>
      {name}
    </Link>
  );
}

/** The … button that opens the row's menu; the same menu opens on a right click or long press on the row. */
function MenuButton({ name, open }: { name: string; open: (el: HTMLElement) => void }) {
  return (
    <button
      type="button"
      aria-label={`Actions for ${name}`}
      aria-haspopup="menu"
      title="Actions"
      className="grid h-8 w-8 flex-none place-items-center rounded-full text-[var(--ink-2)] hover:bg-[var(--hover)] hover:text-[var(--ink)]"
      onClick={(e) => open(e.currentTarget)}
    >
      <LineIcon name="more" size={18} inherit />
    </button>
  );
}

/** Whole hours since a server timestamp. */
function hoursSince(at: string): number {
  const d = stamp(at);
  return d ? Math.max(0, Math.floor((Date.now() - d.getTime()) / 3_600_000)) : 0;
}

/** "7 hours", "1 hour". */
function hoursWord(h: number): string {
  return h === 1 ? '1 hour' : `${h} hours`;
}

/** A grab in SABnzbd or being imported. A download with no new progress for 6 hours is stalled: an amber chip and
 * meter, the sentence of what happens at 24 hours, and the two choices (another release now, or keep waiting). */
export function ActiveRow({ g, actions }: { g: GrabView; actions: GrabActions }) {
  const navigate = useNavigate();
  const name = grabName(g);
  const items = (): ContextMenuItem[] => [
    ...(g.title_id
      ? [{ id: 'open', label: 'Open title', line: 'open' as const, onClick: () => void navigate({ to: '/title/$id', params: { id: g.title_id } }) }]
      : []),
    { id: 'remove', label: 'Remove', line: 'trash', variant: 'danger', divider: !!g.title_id, onClick: () => actions.remove(g, false) },
    { id: 'another', label: 'Remove and find another', line: 'refresh', variant: 'danger', onClick: () => actions.remove(g, true) },
  ];
  const menu = useContextMenu(items, { label: `Actions for ${name}` });
  const pct = Math.max(0, Math.min(100, Math.round(g.progress)));
  const stalled = g.state === 'downloading' && !!g.stalled_since;
  const quiet = stalled ? hoursWord(hoursSince(g.stalled_since)) : '';
  const left = stalled ? null : eta(g.eta_seconds);
  const facts = [g.quality, g.indexer, g.size ? (g.state === 'downloading' ? `${bytes((g.size * pct) / 100)} of ${bytes(g.size)}` : bytes(g.size)) : '']
    .filter(Boolean)
    .join(' · ');

  return (
    <li className={ROW} {...menu.triggerProps}>
      <Thumb poster={g.poster} />
      <div className="grid min-w-0 flex-1 gap-0.5">
        <div className="flex min-w-0 items-center gap-2">
          <TitleLink g={g} />
          {stalled ? (
            <StateChip state="wanted" label="Stalled" />
          ) : (
            <StateChip state={g.state === 'queued' || g.state === 'importing' ? g.state : 'downloading'} />
          )}
        </div>
        <div className="reel-mono truncate text-[12px] text-[var(--ink-2)]" title={g.release_name}>
          {g.release_name}
        </div>
        {g.state === 'downloading' ? (
          <div className="mt-1 flex items-center gap-2.5">
            <div
              className="reel-meter max-w-[360px] flex-1"
              role="progressbar"
              aria-label={`${name} downloaded`}
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={pct}
            >
              <i style={stalled ? { width: `${pct}%`, background: 'var(--reel-warn)' } : { width: `${pct}%` }} />
            </div>
            <span className="reel-mono text-[12px] text-[var(--ink)]">{pct}%</span>
            {left && <span className="reel-mono text-[12px] text-[var(--ink-2)]">{left} left</span>}
            {stalled && <span className="text-[12px] text-[var(--ink-2)]">no progress for {quiet}</span>}
          </div>
        ) : (
          <div className={SUB}>{g.state === 'importing' ? 'Moving into the library' : 'Waiting in SABnzbd'}</div>
        )}
        {facts && <div className={SUB}>{facts}</div>}
        {g.error && <div className="text-[12.5px] text-[var(--reel-bad)]">{g.error}</div>}
        {stalled && (
          <>
            <p className="m-0 text-[12.5px] text-[var(--reel-warn)]">
              No progress for {quiet}. At 24 hours Reel removes it and tries another release.
            </p>
            <div className="mt-1 flex flex-wrap items-center gap-2">
              <Button size="sm" variant="secondary" onClick={() => actions.remove(g, true)} icon={<LineIcon name="refresh" size={16} inherit />}>
                Try another release now
              </Button>
              <button type="button" className={GHOST_LINK} onClick={() => actions.keepWaiting(g)}>
                Keep waiting
              </button>
            </div>
          </>
        )}
      </div>
      <MenuButton name={name} open={(el) => menu.open(el)} />
      {menu.menu}
    </li>
  );
}

/** A finished download waiting for free space on the library's disk: the sentence says how much is left and where
 * to change the margin; Try the import again once space is freed (Reel also tries on its own), or Dismiss. */
function SpaceRow({ g, actions }: { g: GrabView; actions: GrabActions }) {
  return (
    <li className={ROW}>
      <Thumb poster={g.poster} />
      <div className="grid min-w-0 flex-1 gap-1">
        <div className="flex min-w-0 items-center gap-2">
          <TitleLink g={g} />
          <StateChip state="wanted" label="No space" />
        </div>
        <p className="m-0 text-[13.5px] text-[var(--ink)]">{g.error || 'Not enough free space in the library.'}</p>
        <div className="reel-mono truncate text-[12px] text-[var(--ink-2)]" title={g.release_name}>
          {g.release_name}
        </div>
        <div className={SUB}>{[g.indexer, g.quality, g.size ? bytes(g.size) : ''].filter(Boolean).join(' · ')}</div>
        <div className="mt-1 flex flex-wrap items-center gap-2">
          <Button size="sm" variant="primary" onClick={() => actions.retry(g)} icon={<LineIcon name="refresh" size={16} inherit />}>
            Try the import again
          </Button>
          <Button size="sm" variant="secondary" onClick={() => actions.dismiss(g)}>
            Dismiss
          </Button>
          <Link to="/settings/$section" params={{ section: 'library' }} className={GHOST_LINK}>
            Library settings
          </Link>
        </div>
      </div>
    </li>
  );
}

/** A failure Reel gave up on: the reason, then Try another release, Dismiss, or pick one by hand on the title page. */
export function NeedsRow({ g, older = [], actions }: { g: GrabView; older?: GrabView[]; actions: GrabActions }) {
  if (g.needs_space) return <SpaceRow g={g} actions={actions} />;
  const when = g.finished_at || g.grabbed_at;
  return (
    <li className={ROW}>
      <Thumb poster={g.poster} />
      <div className="grid min-w-0 flex-1 gap-1">
        <div className="flex min-w-0 items-center gap-2">
          <TitleLink g={g} />
          <StateChip state="failed" />
        </div>
        <p className="m-0 text-[13.5px] text-[var(--ink)]">{g.error || 'The download failed and Reel stopped trying.'}</p>
        <div className="reel-mono truncate text-[12px] text-[var(--ink-2)]" title={g.release_name}>
          {g.release_name}
        </div>
        <div className={SUB}>
          {[g.indexer, g.quality].filter(Boolean).join(' · ')}
          {when && (
            <>
              {g.indexer || g.quality ? ' · ' : ''}
              <time dateTime={when} title={fullTime(when)}>
                failed {ago(when)}
              </time>
            </>
          )}
          {older.length > 0 && (
            <span title={older.map((o) => o.release_name).join('\n')}>
              {' · '}
              {older.length === 1 ? 'an earlier release failed too' : `${older.length} earlier releases failed too`}
            </span>
          )}
        </div>
        <div className="mt-1 flex flex-wrap items-center gap-2">
          <Button size="sm" variant="primary" onClick={() => actions.retry(g)} icon={<LineIcon name="refresh" size={16} inherit />}>
            Try another release
          </Button>
          <Button size="sm" variant="secondary" onClick={() => actions.dismiss(g, older)}>
            Dismiss
          </Button>
          {g.title_id && (
            <Link to="/title/$id" params={{ id: g.title_id }} className={GHOST_LINK}>
              Pick one by hand
            </Link>
          )}
        </div>
      </div>
    </li>
  );
}

const FINISHED: Record<'imported' | 'failed' | 'removed', { state: 'available' | 'failed' | 'muted'; label: string }> = {
  imported: { state: 'available', label: 'Imported' },
  failed: { state: 'failed', label: 'Failed' },
  removed: { state: 'muted', label: 'Removed' },
};

/** A grab that finished: imported, failed or removed. */
export function RecentRow({ g }: { g: GrabView }) {
  const done = FINISHED[g.state as keyof typeof FINISHED] ?? FINISHED.removed;
  const when = g.finished_at || g.grabbed_at;
  return (
    <li className={ROW}>
      <Thumb poster={g.poster} />
      <div className="grid min-w-0 flex-1 gap-0.5">
        <div className="flex min-w-0 items-center gap-2">
          <TitleLink g={g} />
          <StateChip state={done.state} label={done.label} />
        </div>
        <div className="reel-mono truncate text-[12px] text-[var(--ink-2)]" title={g.release_name}>
          {g.release_name}
        </div>
        {g.state === 'failed' && g.error && <div className="text-[12.5px] text-[var(--reel-bad)]">{g.error}</div>}
        {g.state === 'imported' && g.error && (
          <div className="text-[12.5px] text-[var(--ink-2)]" title="See Left in downloads on this page, or match them by hand in Settings › Import files">
            Some files were left in downloads: {g.error}
          </div>
        )}
      </div>
      {when && (
        <time dateTime={when} title={fullTime(when)} className="reel-mono flex-none pt-0.5 text-[12px] text-[var(--ink-2)]">
          {ago(when)}
        </time>
      )}
    </li>
  );
}
