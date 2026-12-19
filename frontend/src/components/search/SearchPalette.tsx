/**
 * @file SearchPalette.tsx
 * @description The one search. Cmd K, Ctrl K, / (when not typing) or any search button opens it over the page; on a phone
 * it fills the screen. Titles in the library come first, then TMDB (films and series, each with its state: Available,
 * Wanted, 41%, Coming, On Netflix), then people, then places in Settings; before typing it offers the last searches.
 * Films, Series and All narrow the titles; "Show more" asks TMDB for its next page. Arrow keys move, Enter opens the
 * title (its page, which also previews a title not added yet) or the person, Ctrl or Cmd + Enter adds and follows a
 * title that is not in the library (the Add button does the same by touch), Escape closes. Tab stays inside, and the
 * focus goes back to what opened it.
 * Used by: AppShell.
 */
import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';
import { Segmented } from '@frameer/components/ui/Segmented';
import { reel } from '@/api/reel';
import type { Card, DiscoverItem, PersonHit } from '@/api/types';
import { Picture } from '@/components/ui/Picture';
import { StateChip } from '@/components/ui/StateChip';
import { addAndFollow } from '@/components/discover/actions';
import { resetPatches, useItemView, useItems, useWhere } from '@/components/discover/itemStore';
import { itemKey, kindWord } from '@/components/discover/kit';
import { chipOf } from '@/components/discover/model';
import { useDebounced } from '@/components/discover/useLoad';
import { cardChip } from '@/components/library/cardChip';
import { useOpenTitle } from '@/components/title/openTitle';
import { useIsAdmin } from '@/stores/auth';
import { matchSettings, settingsIndex, type SettingHit } from './settingsIndex';
import './palette.css';

const RECENT_KEY = 'reel.search.recent';
type KindFilter = 'all' | 'film' | 'series';
const KINDS = [
  { id: 'all', label: 'All' },
  { id: 'film', label: 'Films' },
  { id: 'series', label: 'Series' },
] as const;

function recent(): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(RECENT_KEY) ?? '[]');
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string').slice(0, 6) : [];
  } catch {
    return [];
  }
}
function remember(q: string) {
  const t = q.trim();
  if (!t) return;
  localStorage.setItem(RECENT_KEY, JSON.stringify([t, ...recent().filter((x) => x.toLowerCase() !== t.toLowerCase())].slice(0, 6)));
}

interface Answer {
  query: string;
  library: Card[];
  results: DiscoverItem[];
  people: PersonHit[];
  error?: string;
  page: number;
  more: boolean;
}

interface Hit {
  key: string;
  group: 'Recent' | 'In your library' | 'On TMDB' | 'People' | 'Settings' | '';
  title: string;
  line: string;
  poster?: string;
  shape?: 'poster' | 'person';
  icon?: 'clock' | 'settings' | 'more';
  /** A TMDB title: its state chip and Add button. */
  item?: DiscoverItem;
  card?: Card;
  /** Stays in the palette (a recent search, Show more); the others close it. */
  stays?: boolean;
  go: () => void;
}

const lineOf = (kind: 'film' | 'series', year: number) => [kindWord(kind), year || ''].filter(Boolean).join(' · ');

/** The state of a TMDB title now, patches included (the key handler cannot use the hook). */
function libraryNow(item: DiscoverItem) {
  const p = useItems.getState().patches[itemKey(item)];
  return { inLibrary: (p?.library !== undefined ? p.library : item.library) !== null, busy: !!p?.busy };
}

function TmdbExtras({ item }: { item: DiscoverItem }) {
  const view = useItemView(item);
  const chip = chipOf(view);
  return (
    <>
      <StateChip state={chip.state} progress={chip.progress} label={chip.label} plain />
      {!view.library && (
        <button
          type="button"
          tabIndex={-1}
          className="reel-pal-add"
          disabled={view.busy}
          aria-label={`Add and follow ${item.title}`}
          onMouseDown={(e) => e.preventDefault()}
          onClick={(e) => {
            e.stopPropagation();
            void addAndFollow(item);
          }}
        >
          <LineIcon name="plus" size={14} inherit />
          <span>Add</span>
        </button>
      )}
    </>
  );
}

export function SearchPalette({ initial = '', onClose }: { initial?: string; onClose: () => void }) {
  const navigate = useNavigate();
  const openTitle = useOpenTitle();
  const admin = useIsAdmin();
  const [q, setQ] = useState(initial);
  const [kind, setKind] = useState<KindFilter>('all');
  const [activeKey, setActiveKey] = useState('');
  const query = useDebounced(q.trim(), 200);
  const [answer, setAnswer] = useState<Answer | null>(null);
  const found = query && answer?.query === query ? answer : null;
  const [busy, setBusy] = useState(false);
  const [moreBusy, setMoreBusy] = useState(false);
  const [moreError, setMoreError] = useState('');
  const [failed, setFailed] = useState('');
  const [settings, setSettings] = useState<SettingHit[]>([]);
  const dialog = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const opener = useRef<Element | null>(document.activeElement);

  useEffect(() => {
    void settingsIndex().then(setSettings);
    box.current?.focus();
    box.current?.select();
    const back = opener.current;
    // The page under a phone's full-screen palette must not scroll behind it.
    const overflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => {
      document.body.style.overflow = overflow;
      if (back instanceof HTMLElement && back.isConnected) back.focus();
    };
  }, []);

  useEffect(() => {
    if (!query) return;
    const ctl = new AbortController();
    // Shown only once a request has been out for a moment, so a fast answer does not flash a busy state.
    const slow = window.setTimeout(() => setBusy(true), 200);
    reel
      .discoverSearch(query, 1, ctl.signal)
      .then((r) => {
        resetPatches();
        setFailed('');
        setMoreError('');
        setAnswer({ query, library: r.library ?? [], results: r.results ?? [], people: r.people ?? [], error: r.error, page: 1, more: !!r.more });
      })
      .catch((err: unknown) => {
        if (!ctl.signal.aborted) setFailed(err instanceof Error ? err.message : 'The search did not answer.');
      })
      .finally(() => {
        window.clearTimeout(slow);
        setBusy(false);
      });
    return () => {
      window.clearTimeout(slow);
      ctl.abort();
    };
  }, [query]);

  const showMore = () => {
    if (!found || moreBusy) return;
    setMoreBusy(true);
    setMoreError('');
    reel
      .discoverSearch(found.query, found.page + 1)
      .then((r) => {
        setAnswer((a) => {
          if (!a || a.query !== found.query) return a;
          const have = new Set(a.results.map(itemKey));
          return { ...a, results: [...a.results, ...(r.results ?? []).filter((it) => !have.has(itemKey(it)))], page: a.page + 1, more: !!r.more };
        });
      })
      .catch((err: unknown) => setMoreError(err instanceof Error ? err.message : 'TMDB did not answer.'))
      .finally(() => setMoreBusy(false));
  };

  const library = useMemo(() => (found?.library ?? []).filter((c) => kind === 'all' || c.kind === kind), [found, kind]);
  const tmdb = useMemo(() => {
    const have = new Set((found?.library ?? []).map((c) => itemKey(c)));
    return (found?.results ?? []).filter((it) => !have.has(itemKey(it)) && (kind === 'all' || it.kind === kind));
  }, [found, kind]);
  useWhere(tmdb);

  const hits: Hit[] = useMemo(() => {
    const close = (to: () => void) => () => {
      remember(q);
      onClose();
      to();
    };
    if (!q.trim()) {
      return recent().map((r) => ({ key: `r-${r}`, group: 'Recent', title: r, line: 'Search again', icon: 'clock', stays: true, go: () => setQ(r) }));
    }
    const out: Hit[] = [];
    for (const c of library) {
      out.push({ key: `l-${c.id}`, group: 'In your library', title: c.title, line: lineOf(c.kind, c.year), poster: c.poster, card: c, go: close(() => openTitle({ id: c.id, kind: c.kind, tmdbId: c.tmdb_id })) });
    }
    for (const it of tmdb) {
      out.push({ key: `t-${itemKey(it)}`, group: 'On TMDB', title: it.title, line: lineOf(it.kind, it.year), poster: it.poster, item: it, go: close(() => openTitle({ kind: it.kind, tmdbId: it.tmdb_id })) });
    }
    if (found?.more && !found.error) {
      out.push({ key: 'more', group: '', title: moreBusy ? 'Loading more…' : 'Show more from TMDB', line: moreError || 'The next page of results', icon: 'more', stays: true, go: showMore });
    }
    if (kind === 'all') {
      for (const p of found?.people ?? []) {
        out.push({ key: `p-${p.id}`, group: 'People', title: p.name, line: p.department || 'Person', poster: p.picture, shape: 'person', go: close(() => void navigate({ to: '/person/$id', params: { id: String(p.id) } })) });
      }
      for (const s of matchSettings(settings, q, admin)) {
        out.push({ key: `s-${s.section.id}-${s.anchor}`, group: 'Settings', title: s.anchor ? s.label : s.section.label, line: s.anchor ? `Settings › ${s.section.label}` : s.section.description, icon: 'settings', go: close(() => void navigate({ to: '/settings/$section', params: { section: s.section.id }, hash: s.anchor || undefined })) });
      }
    }
    return out;
    // showMore reads the latest answer through its own closure on every render, so it is not a dependency.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [q, library, tmdb, found, kind, moreBusy, moreError, settings, admin, navigate, openTitle, onClose]);

  const at = hits.findIndex((h) => h.key === activeKey);
  const active = at < 0 ? 0 : at;
  const setActive = (i: number) => setActiveKey(hits[i]?.key ?? '');
  useEffect(() => {
    list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView?.({ block: 'nearest' });
  }, [active, hits.length]);

  const onKey = (e: KeyboardEvent | globalThis.KeyboardEvent) => {
    // Typing in the box, or the focus on the page after a click: both steer the list.
    const inBox = e.target === box.current || !dialog.current?.contains(e.target as Node);
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      onClose();
    } else if (e.key === 'Tab') {
      // Focus trap: Tab and Shift+Tab stay among the dialog's own controls.
      const items = Array.from(dialog.current?.querySelectorAll<HTMLElement>('input, button:not([disabled]):not([tabindex="-1"]), [tabindex="0"]') ?? []).filter((el) => getComputedStyle(el).display !== 'none');
      if (items.length === 0) return;
      const i = items.indexOf(document.activeElement as HTMLElement);
      const next = e.shiftKey ? (i <= 0 ? items.length - 1 : i - 1) : i === items.length - 1 ? 0 : i + 1;
      e.preventDefault();
      items[next].focus();
    } else if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && inBox) {
      e.preventDefault();
      if (hits.length) setActive((active + (e.key === 'ArrowDown' ? 1 : hits.length - 1)) % hits.length);
    } else if (e.key === 'Enter' && inBox) {
      e.preventDefault();
      const hit = hits[active];
      if (!hit) return;
      if ((e.ctrlKey || e.metaKey) && hit.item) {
        if (!libraryNow(hit.item).inLibrary && !libraryNow(hit.item).busy) void addAndFollow(hit.item);
      } else hit.go();
    }
  };

  // Keys are heard on the window while the palette is open, so Tab and Escape still work if a click left the focus on the page.
  const keys = useRef(onKey);
  useEffect(() => {
    keys.current = onKey;
  });
  useEffect(() => {
    const handler = (e: globalThis.KeyboardEvent) => keys.current(e);
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, []);

  const heads = hits.map((h, i) => (h.group && (i === 0 || hits[i - 1].group !== h.group) ? h.group : ''));
  const typed = q.trim();
  const settled = !!typed && typed === query && !!found;
  const nothing = settled && hits.length === 0;
  return (
    <div className="reel-pal-backdrop" onMouseDown={onClose}>
      <div ref={dialog} role="dialog" aria-modal="true" aria-label="Search" className="reel-pal" onMouseDown={(e) => e.stopPropagation()}>
        <div className="reel-pal-box">
          <LineIcon name="search" size={18} />
          <input
            ref={box}
            type="search"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Search films, series, people and settings"
            aria-label="Search films, series, people and settings"
            aria-controls="reel-pal-list"
            aria-activedescendant={hits[active] ? `pal-${hits[active].key}` : undefined}
            enterKeyHint="search"
            autoComplete="off"
            spellCheck={false}
          />
          {busy && <span className="reel-pal-busy" aria-hidden="true" />}
          {q && (
            <button
              type="button"
              className="reel-pal-clear"
              aria-label="Clear the search"
              onClick={() => {
                setQ('');
                box.current?.focus();
              }}
            >
              <LineIcon name="close" size={14} inherit />
            </button>
          )}
          <kbd className="reel-pal-esc">Esc</kbd>
          <button type="button" className="reel-pal-cancel" onClick={onClose}>
            Cancel
          </button>
        </div>
        <div className="reel-pal-kinds">
          <Segmented label="Show" options={KINDS} value={kind} onChange={setKind} />
        </div>
        <div ref={list} id="reel-pal-list" role="listbox" aria-label="Results" aria-busy={busy} className="reel-pal-list" onMouseDown={(e) => e.preventDefault()}>
          {hits.map((h, i) => (
            <div key={h.key}>
              {heads[i] && <div className="reel-pal-group">{heads[i]}</div>}
              <div id={`pal-${h.key}`} role="option" aria-selected={i === active} className="reel-pal-hit" onMouseEnter={() => setActive(i)} onClick={h.go}>
                {h.poster !== undefined ? (
                  <Picture path={h.poster} size="w92" alt="" fallback="" shape={h.shape === 'person' ? 'free' : 'poster'} className={h.shape === 'person' ? 'reel-pal-poster person' : 'reel-pal-poster'} />
                ) : (
                  <span className="reel-pal-icon">
                    <LineIcon name={h.icon === 'clock' ? 'recent' : h.icon === 'more' ? 'plus' : 'settings'} size={16} />
                  </span>
                )}
                <span className="reel-pal-text">
                  <span className="reel-pal-title">{h.title}</span>
                  <span className="reel-pal-line">{h.line}</span>
                </span>
                {h.item && <TmdbExtras item={h.item} />}
                {h.card && <StateChip {...cardChip(h.card)} plain />}
                {i === active && !h.item && <kbd className="reel-pal-enter">Enter</kbd>}
              </div>
            </div>
          ))}
          {failed && !found && <p className="reel-pal-none">The search did not answer: {failed}</p>}
          {found?.error && <p className="reel-pal-none">{found.error}</p>}
          {nothing && !found?.error && <p className="reel-pal-none">Nothing found for “{typed}”. Check the spelling, or try the original title.</p>}
          {!typed && hits.length === 0 && <p className="reel-pal-none">Type a title, an actor or a director, or a setting such as “keep replaced”.</p>}
        </div>
        <div className="reel-pal-foot">
          <span>
            <kbd>↑</kbd>
            <kbd>↓</kbd> move
          </span>
          <span>
            <kbd>Enter</kbd> open
          </span>
          <span>
            <kbd>Ctrl</kbd>
            <kbd>Enter</kbd> add and follow
          </span>
        </div>
      </div>
    </div>
  );
}
