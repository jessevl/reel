/**
 * @file ProblemsView.tsx
 * @description Activity › Problems: what the household reported about files, Open first (newest first) and then Fixed
 * lately (the last 30 days, dimmed, with Reopen). A row says what and where (poster, title and episode, the kind
 * chip), who reported it, when and from where, the sentence (their note, else what Reel found, else the kind), and
 * what can be done: a turned-down release shows its replacement download; a subtitles problem offers Fix the
 * timing… (the player's popover) and Choose another subtitle… (the title's chooser); a told-only problem can still
 * turn its release down; every open one can be marked fixed.
 *
 * Rules: anyone in the household may act on any problem. Actions act at once: the row moves before the server
 * answers, a toast confirms (Mark fixed has Undo), a refusal reloads with the server's sentence. The list refreshes
 * every 5 s while a replacement downloads, 30 s otherwise, and not while the tab is hidden; `onCount` tells the
 * screen how many are open (for the segment's label).
 * Used by: components/activity/ActivityScreen (the Problems segment).
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { Button } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { reelProblems } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { Problem } from '@/api/types';
import { Row } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { Picture } from '@/components/ui/Picture';
import { ago } from '@/lib/format';
import { toast } from '@/stores/toast';
import { fullTime } from '@/components/activity/words';
import { chooseSubtitleHref, problemName, timingHref } from './kinds';
import './problems.css';

const FAST_MS = 5_000;
const SLOW_MS = 30_000;

interface Lists {
  open: Problem[];
  fixed: Problem[];
}

function chipState(p: Problem): string {
  if (p.state === 'fixed' || p.kind === 'other') return 'muted';
  return p.kind === 'subtitles' ? 'warn' : 'failed';
}

/** The row's sentence: the reporter's words, else what Reel found, else the kind. */
function sentence(p: Problem): string {
  if (p.note) return p.note;
  if (p.facts) return p.facts;
  return `${p.label}.`;
}

function useProblems(onCount?: (n: number) => void) {
  const [lists, setLists] = useState<Lists | null>(null);
  const [error, setError] = useState('');
  const loadRef = useRef<() => void>(() => undefined);
  const countRef = useRef(onCount);
  useEffect(() => {
    countRef.current = onCount;
  });

  useEffect(() => {
    let alive = true;
    let timer: number | undefined;
    let seq = 0;
    const load = async () => {
      window.clearTimeout(timer);
      const mine = ++seq;
      let delay = SLOW_MS;
      try {
        const [open, fixed] = await Promise.all([reelProblems.list('open'), reelProblems.list('fixed')]);
        if (!alive || mine !== seq) return;
        setLists({ open: open.problems, fixed: fixed.problems });
        setError('');
        countRef.current?.(open.open);
        if (open.problems.some((p) => p.state === 'replacing')) delay = FAST_MS;
      } catch (err) {
        if (!alive || mine !== seq) return;
        setError(messageOf(err));
      }
      if (!document.hidden) timer = window.setTimeout(() => void load(), delay);
    };
    const onVisibility = () => {
      if (document.hidden) window.clearTimeout(timer);
      else void load();
    };
    loadRef.current = () => void load();
    void load();
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      alive = false;
      window.clearTimeout(timer);
      document.removeEventListener('visibilitychange', onVisibility);
      loadRef.current = () => undefined;
    };
  }, []);

  const refresh = useCallback(() => loadRef.current(), []);
  return { lists, setLists, error, refresh };
}

export function ProblemsView({ onCount }: { onCount?: (open: number) => void }) {
  const navigate = useNavigate();
  const { lists, setLists, error, refresh } = useProblems(onCount);

  const move = (p: Problem, to: 'open' | 'fixed') =>
    setLists((l) => {
      if (!l) return l;
      const open = l.open.filter((x) => x.id !== p.id);
      const fixed = l.fixed.filter((x) => x.id !== p.id);
      const moved = { ...p, state: to === 'fixed' ? ('fixed' as const) : ('open' as const) };
      return to === 'fixed' ? { open, fixed: [moved, ...fixed] } : { open: [moved, ...open], fixed };
    });

  const setState = async (p: Problem, to: 'open' | 'fixed', done: string, undo?: () => void) => {
    move(p, to);
    try {
      await reelProblems.setState(p.id, to);
      toast(done, undo ? { label: 'Undo', run: undo } : undefined);
    } catch (err) {
      toast.error(messageOf(err));
    } finally {
      refresh();
    }
  };

  const actions: RowActions = {
    fixed: (p) => void setState(p, 'fixed', `Marked fixed: ${problemName(p)}.`, () => void setState({ ...p, state: 'fixed' }, 'open', 'Reopened.')),
    reopen: (p) => void setState(p, 'open', `Reopened: ${problemName(p)}.`),
    replace: (p) =>
      void (async () => {
        try {
          await reelProblems.replace(p.id);
          toast(`Reel turned ${p.release_name} down and is looking for another.`);
        } catch (err) {
          toast.error(messageOf(err));
        } finally {
          refresh();
        }
      })(),
    go: (href) => void navigate({ href }),
  };

  if (!lists) {
    if (error) {
      return (
        <Empty picture="error" icon="warning" title="Problems did not load" action={<Button size="sm" variant="secondary" onClick={refresh}>Try again</Button>}>
          {error}
        </Empty>
      );
    }
    return <Loading label="Loading problems…" />;
  }

  if (lists.open.length === 0 && lists.fixed.length === 0) {
    return (
      <Empty picture="history" icon="flag" title="No problems reported">
        When a file plays badly, the flag in the player (or Report a problem… on a title) tells the household. It shows here until it is fixed.
      </Empty>
    );
  }

  return (
    <>
      <Row title="Open" note={lists.open.length === 1 ? '1 problem' : `${lists.open.length} problems`}>
        {lists.open.length === 0 ? (
          <p className="m-0 text-[13.5px] text-[var(--ink-2)]">Nothing open. Everything reported was fixed.</p>
        ) : (
          <ul className="reel-list m-0 list-none p-0">
            {lists.open.map((p) => (
              <ProblemRow key={p.id} p={p} actions={actions} />
            ))}
          </ul>
        )}
      </Row>
      {lists.fixed.length > 0 && (
        <Row title="Fixed lately" note="Kept 30 days">
          <ul className="reel-list m-0 list-none p-0">
            {lists.fixed.map((p) => (
              <ProblemRow key={p.id} p={p} actions={actions} />
            ))}
          </ul>
        </Row>
      )}
    </>
  );
}

interface RowActions {
  fixed: (p: Problem) => void;
  reopen: (p: Problem) => void;
  replace: (p: Problem) => void;
  go: (href: string) => void;
}

function Who({ p }: { p: Problem }) {
  const when = p.state === 'fixed' ? p.fixed_at : p.created_at;
  const where = p.source === 'player' ? 'in the player' : 'from the title page';
  return (
    <div className="pr-row-who">
      {p.reporter.name}
      {' · '}
      <time dateTime={p.created_at} title={fullTime(p.created_at)}>
        {ago(p.created_at)}
      </time>
      {p.state !== 'fixed' && <> · {where}</>}
      {p.state === 'fixed' && when && p.fixed_by && (
        <>
          {' · fixed by '}
          {p.fixed_by.name}
        </>
      )}
    </div>
  );
}

/** What a turned-down release is waiting for: the replacement's download, or the search for one. */
function Replacing({ p }: { p: Problem }) {
  const g = p.replacement;
  if (!g) {
    return (
      <p className="pr-row-line">
        <span className="quiet">{p.looked ? 'Reel turned the release down and has not found another yet. It keeps looking every day.' : 'Reel turned the release down and is looking for another.'}</span>
      </p>
    );
  }
  const pct = Math.max(0, Math.min(100, Math.round(g.progress)));
  let state = `${pct} %`;
  if (g.state === 'queued') state = 'waiting in SABnzbd';
  if (g.state === 'importing') state = 'moving into the library';
  if (g.state === 'imported') state = 'in the library';
  if (g.state === 'failed') state = 'failed; Reel looks for another';
  return (
    <>
      <p className="pr-row-line">
        <span className="quiet">Reel turned the release down and is getting another:</span>
      </p>
      <div className="pr-row-meter">
        <div className="reel-meter" role="progressbar" aria-label={`Replacement for ${problemName(p)}`} aria-valuemin={0} aria-valuemax={100} aria-valuenow={pct}>
          <i style={{ width: `${g.state === 'downloading' || g.state === 'importing' || g.state === 'imported' ? pct : 0}%` }} />
        </div>
        <span>
          Found <span className="reel-mono">{g.release_name}</span> · {state}
        </span>
      </div>
    </>
  );
}

function ProblemRow({ p, actions }: { p: Problem; actions: RowActions }) {
  const done = p.state === 'fixed';
  const subtitles = p.kind === 'subtitles' && p.action === 'subtitles';
  return (
    <li className={`pr-row${done ? ' done' : ''}`}>
      <div className="pr-row-poster">
        <Picture path={p.poster} size="w92" alt="" fallback="" />
      </div>
      <div className="pr-row-body">
        <div className="pr-row-top">
          {p.title_id ? (
            <Link to="/title/$id" params={{ id: p.title_id }} className="pr-row-title">
              {problemName(p)}
            </Link>
          ) : (
            <span className="pr-row-title">{problemName(p)}</span>
          )}
          <span className="reel-chip" data-state={chipState(p)}>
            {p.label}
          </span>
        </div>
        <Who p={p} />
        {done ? (
          <p className="pr-row-line">
            {p.resolution || 'Fixed.'}{' '}
            <button type="button" className="pr-link" onClick={() => actions.reopen(p)}>
              Reopen
            </button>
          </p>
        ) : (
          <>
            <p className="pr-row-line">{sentence(p)}</p>
            {p.state === 'replacing' && <Replacing p={p} />}
            <div className="pr-row-acts">
              {subtitles && !p.file_gone && (
                <>
                  <Button size="sm" variant="primary" icon={<LineIcon name="captions" size={15} inherit />} onClick={() => actions.go(timingHref(p.file_id, p.episode_id || undefined))}>
                    Fix the timing…
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => actions.go(chooseSubtitleHref(p.title_id, p.file_id))}>
                    Choose another subtitle…
                  </Button>
                </>
              )}
              {p.state === 'open' && !subtitles && !p.file_gone && (
                <Button size="sm" variant="secondary" icon={<LineIcon name="refresh" size={15} inherit />} onClick={() => actions.replace(p)}>
                  Find another release
                </Button>
              )}
              <Button size="sm" variant="ghost" icon={<LineIcon name="check" size={15} inherit />} onClick={() => actions.fixed(p)}>
                Mark fixed
              </Button>
            </div>
            {p.file_gone && p.state === 'open' && <p className="pr-row-who">The file is no longer in the library.</p>}
          </>
        )}
      </div>
    </li>
  );
}
