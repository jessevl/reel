/**
 * @file LogsView.tsx
 * @description The Logs tab: Reel's log newest first, filtered by level (All, Warnings and errors, Errors), area and
 * words, with Live (new lines arrive at the top every few seconds; scrolling down pauses it), Download (today's file)
 * and Older lines at the foot. A line opens to its details (the request, the answer, how long it took) with Copy, for
 * a bug report. On a phone the time, level and area sit above the message.
 * Rules: the server masks keys, passwords and indexer links before a line is kept; filters ask the server again (the
 * log is longer than a page); Live asks only for what is newer than the newest line shown.
 * Used by: LogsScreen.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { Segmented, type SegmentedOption } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { reelStatus } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { LogEntry, LogLevel } from '@/api/types';
import { Empty, Loading } from '@/components/ui/Empty';
import { Btn } from '@/components/settings/kit';
import { toast } from '@/stores/toast';
import type { StatusLine } from './LogsScreen';

type LevelChoice = 'all' | 'warn' | 'error';

const LEVELS: SegmentedOption<LevelChoice>[] = [
  { id: 'all', label: 'All' },
  { id: 'warn', label: 'Warnings and errors' },
  { id: 'error', label: 'Errors' },
];

const AREAS = ['Downloads', 'Indexers', 'Library', 'Playback', 'Subtitles', 'Lists', 'Jobs', 'Reel'];
const LEVEL_WORD: Record<LogLevel, string> = { info: 'Info', warn: 'Warning', error: 'Error' };
const PAGE = 100;
const LIVE_EVERY = 4000;

/** "14:02:12" today, "12 Nov 14:02" before. */
function when(iso: string): string {
  const d = new Date(iso);
  const today = new Date();
  if (d.toDateString() === today.toDateString()) return d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit', second: '2-digit' });
  return `${d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })} ${d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })}`;
}

function asText(e: LogEntry): string {
  const head = `${new Date(e.time).toISOString()}  ${e.level}  ${e.area}  ${e.message}`;
  return [head, ...(e.details ?? []).map((d) => `  ${d.key}: ${d.value}`)].join('\n');
}

/** The search box asks the server once typing pauses. */
function useSettled(value: string, ms = 300): string {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const id = window.setTimeout(() => setSettled(value), ms);
    return () => window.clearTimeout(id);
  }, [value, ms]);
  return settled;
}

function LogLine({ e, open, onToggle }: { e: LogEntry; open: boolean; onToggle: () => void }) {
  const details = e.details ?? [];
  const copy = () => {
    void navigator.clipboard.writeText(asText(e)).then(
      () => toast('The line and its details are on the clipboard.'),
      () => toast.error('The clipboard could not be used here.'),
    );
  };
  return (
    <li className="lg-line" data-open={open || undefined}>
      <button type="button" className="lg-line-head" aria-expanded={open} onClick={onToggle}>
        <span className="lg-time">{when(e.time)}</span>
        <span className="lg-level" data-level={e.level}>
          {LEVEL_WORD[e.level]}
        </span>
        <span className="lg-area">{e.area}</span>
        <span className="lg-msg">{e.message}</span>
        <LineIcon name={open ? 'chevrondown' : 'chevronright'} size={14} inherit className="lg-chev" />
      </button>
      {open ? (
        <div className="lg-details">
          {details.length > 0 ? (
            <dl>
              {details.map((d, i) => (
                <div key={`${d.key}-${i}`}>
                  <dt>{d.key}</dt>
                  <dd>{d.value}</dd>
                </div>
              ))}
            </dl>
          ) : (
            <p className="lg-nodetails">No details behind this line.</p>
          )}
          <button type="button" className="lg-copy" onClick={copy}>
            Copy
          </button>
        </div>
      ) : null}
    </li>
  );
}

export function LogsView({ onStatus }: { onStatus: (s: StatusLine) => void }) {
  const [level, setLevel] = useState<LevelChoice>('all');
  const [area, setArea] = useState('');
  const [text, setText] = useState('');
  const q = useSettled(text.trim());
  const [entries, setEntries] = useState<LogEntry[] | null>(null);
  const [more, setMore] = useState(false);
  const [today, setToday] = useState(0);
  const [kept, setKept] = useState(14);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState<number | null>(null);
  const [live, setLive] = useState(true);
  const [scrolled, setScrolled] = useState(false);
  const [loadingOlder, setLoadingOlder] = useState(false);
  const [downloading, setDownloading] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const newest = useRef(0);

  const filters = useCallback(() => ({ level: level === 'all' ? ('' as const) : level, area, q }), [level, area, q]);

  // A new filter reads the newest page again.
  useEffect(() => {
    let alive = true;
    reelStatus.logs({ ...filters(), limit: PAGE }).then(
      (p) => {
        if (!alive) return;
        setEntries(p.entries);
        setMore(p.more);
        setToday(p.today);
        setKept(p.kept_days);
        setError(null);
        newest.current = p.entries[0]?.id ?? newest.current;
      },
      (err: unknown) => alive && setError(messageOf(err)),
    );
    return () => {
      alive = false;
    };
  }, [filters]);

  // Scrolling down pauses Live; back at the top it carries on.
  useEffect(() => {
    const scroller = root.current?.closest('.reel-scroll');
    if (!scroller) return;
    const onScroll = () => setScrolled(scroller.scrollTop > 60);
    scroller.addEventListener('scroll', onScroll, { passive: true });
    return () => scroller.removeEventListener('scroll', onScroll);
  }, []);

  const flowing = live && !scrolled && entries !== null;
  useEffect(() => {
    if (!flowing) return;
    const id = window.setInterval(() => {
      if (document.visibilityState !== 'visible' || newest.current === 0) return;
      reelStatus.logs({ ...filters(), after: newest.current, limit: 200 }).then(
        (p) => {
          setToday(p.today);
          if (p.entries.length === 0) return;
          newest.current = p.entries[0].id;
          setEntries((cur) => [...p.entries, ...(cur ?? [])].slice(0, 2000));
        },
        () => undefined,
      );
    }, LIVE_EVERY);
    return () => window.clearInterval(id);
  }, [flowing, filters]);

  // The newest id also moves when the first page had nothing in it.
  useEffect(() => {
    if (entries && entries.length && entries[0].id > newest.current) newest.current = entries[0].id;
  }, [entries]);

  useEffect(() => {
    onStatus({ parts: [`${today.toLocaleString('en-GB')} lines today`], right: 'Newest first' });
  }, [today, onStatus]);

  const older = async () => {
    if (!entries?.length) return;
    setLoadingOlder(true);
    try {
      const p = await reelStatus.logs({ ...filters(), before: entries[entries.length - 1].id, limit: PAGE });
      setEntries([...entries, ...p.entries]);
      setMore(p.more);
    } catch (err) {
      toast.error(messageOf(err));
    } finally {
      setLoadingOlder(false);
    }
  };

  const download = async () => {
    setDownloading(true);
    try {
      const { name, blob } = await reelStatus.downloadLog();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = name;
      a.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (err) {
      toast.error(messageOf(err));
    } finally {
      setDownloading(false);
    }
  };

  const filtered = level !== 'all' || area !== '' || q !== '';
  let list;
  if (entries === null) {
    list = error ? (
      <Empty picture="error" icon="warning" title="The log did not load">
        {error}
      </Empty>
    ) : (
      <Loading label="Reading the log…" />
    );
  } else if (entries.length === 0) {
    list = (
      <Empty picture="nothing-found" icon="search" title={filtered ? 'No lines match' : 'Nothing logged yet'}>
        {filtered ? 'Try another level, area or word.' : 'Lines appear here as Reel works: grabs, imports, searches and jobs.'}
      </Empty>
    );
  } else {
    list = (
      <div className="lg-table">
        <div className="lg-cols" aria-hidden="true">
          <span>Time</span>
          <span>Level</span>
          <span>Area</span>
          <span>Message</span>
        </div>
        <ul aria-label="Log lines">
          {entries.map((e) => (
            <LogLine key={e.id} e={e} open={open === e.id} onToggle={() => setOpen(open === e.id ? null : e.id)} />
          ))}
        </ul>
      </div>
    );
  }

  return (
    <div ref={root} className="lg-view">
      <div className="lg-tools">
        <Segmented label="Level" options={LEVELS} value={level} onChange={setLevel} />
        <label className="lg-select">
          <span className="sr-only">Area</span>
          <select value={area} onChange={(e) => setArea(e.target.value)}>
            <option value="">All areas</option>
            {AREAS.map((a) => (
              <option key={a} value={a}>
                {a}
              </option>
            ))}
          </select>
          <LineIcon name="chevrondown" size={14} inherit />
        </label>
        <label className="lg-search">
          <LineIcon name="search" size={15} inherit />
          <span className="sr-only">Filter the log</span>
          <input type="search" value={text} placeholder="Filter the log: a title, a release, an error" onChange={(e) => setText(e.target.value)} spellCheck={false} />
        </label>
        <button type="button" className="lg-live" data-on={flowing || undefined} aria-pressed={live} onClick={() => setLive(!live)} title={live ? 'Pause new lines' : 'Show new lines as they come'}>
          <span className="dot" aria-hidden="true" />
          {flowing ? 'Live' : live && scrolled ? 'Paused while you scroll' : 'Paused'}
        </button>
        <Btn icon="download" busy={downloading} onClick={() => void download()}>
          Download
        </Btn>
      </div>
      {list}
      {entries && entries.length > 0 && more ? (
        <div className="lg-older">
          <Btn busy={loadingOlder} onClick={() => void older()}>
            {loadingOlder ? 'Reading…' : 'Older lines'}
          </Btn>
        </div>
      ) : null}
      <p className="lg-foot">
        Today {today.toLocaleString('en-GB')} lines · kept {kept} days · keys, passwords and indexer links are always masked
      </p>
    </div>
  );
}
