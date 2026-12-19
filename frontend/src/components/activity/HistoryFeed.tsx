/**
 * @file HistoryFeed.tsx
 * @description What happened in the library, newest first, grouped by day in the viewer's time zone: grabbed, imported,
 * upgraded, failed, removed, deleted, missing, subtitles, added. Each line has its event's icon, the server's sentence,
 * the title as a link and the time (minutes or hours ago today, the clock time on older days, whose heading already
 * says the day).
 *
 * Rules: the first page is 100 events; "Show older" asks for the next 100 before the oldest one shown (`before=<at>&before_id=<id>`, so events in the same second are not skipped).
 * When `freshKey` changes (a grab finished or was removed) the first page is asked again and merged in front of what is
 * shown, so older pages already loaded stay. Failures are shown in the "bad" ink; coral stays for actions.
 * Used by: ActivityScreen (under Recent on the desktop, its own segment on the phone).
 */
import { useEffect, useMemo, useRef, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';
import { Button } from '@frameer/components';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { HistoryEvent } from '@/api/types';
import { Empty, Loading } from '@/components/ui/Empty';
import { ago, stamp } from '@/lib/format';
import { toast } from '@/stores/toast';
import { clockTime, dayHeading, dayKey, eventIcon, fullTime, localDay } from './words';

const PAGE = 100;
const DAY_MS = 24 * 60 * 60 * 1000;

/** New events first, then the ones already shown that the new page does not repeat. */
function merge(head: HistoryEvent[], shown: HistoryEvent[]): HistoryEvent[] {
  const seen = new Set(head.map((e) => e.id));
  return [...head, ...shown.filter((e) => !seen.has(e.id))];
}

function within24h(at: string, now: number): boolean {
  const d = stamp(at);
  return !!d && now - d.getTime() < DAY_MS;
}

function EventRow({ e, now }: { e: HistoryEvent; now: number }) {
  const bad = e.event === 'failed' || e.event === 'missing';
  return (
    <li className="flex items-start gap-3 px-3.5 py-2.5">
      <span className="mt-0.5 flex-none" style={{ color: bad ? 'var(--reel-bad)' : 'var(--ink-2)' }}>
        <LineIcon name={eventIcon(e.event)} size={18} inherit aria-label={e.event} />
      </span>
      <div className="grid min-w-0 flex-1 gap-0.5">
        <p className="m-0 break-words text-[13.5px] text-[var(--ink)]">{e.message}</p>
        {e.title_id && e.title && (
          <Link to="/title/$id" params={{ id: e.title_id }} className="w-max max-w-full truncate text-[12.5px] text-[var(--ink-2)] underline-offset-2 hover:text-[var(--ink)] hover:underline">
            {e.title}
          </Link>
        )}
      </div>
      <time dateTime={e.at} title={fullTime(e.at)} className="reel-mono flex-none pt-0.5 text-[12px] text-[var(--ink-2)]">
        {within24h(e.at, now) ? ago(e.at) : clockTime(e.at)}
      </time>
    </li>
  );
}

export function HistoryFeed({ freshKey }: { freshKey: string }) {
  const [events, setEvents] = useState<HistoryEvent[] | null>(null);
  const [failed, setFailed] = useState('');
  const [more, setMore] = useState(false);
  const [busy, setBusy] = useState(false);
  // The time the rows are measured against; renewed with every page so "5 min ago" moves along with the polls.
  const [now, setNow] = useState(() => Date.now());
  // Whether a first page has arrived: only that one decides if there are older pages; a refreshed head does not.
  const loaded = useRef(false);

  useEffect(() => {
    let alive = true;
    reel
      .history({ limit: PAGE })
      .then(({ events: head }) => {
        if (!alive) return;
        if (!loaded.current) setMore(head.length === PAGE);
        loaded.current = true;
        setEvents((shown) => (shown ? merge(head, shown) : head));
        setFailed('');
        setNow(Date.now());
      })
      .catch((err: unknown) => {
        if (alive) setFailed(messageOf(err));
      });
    return () => {
      alive = false;
    };
  }, [freshKey]);

  const older = async () => {
    const last = events?.[events.length - 1];
    if (!last) return;
    setBusy(true);
    try {
      const { events: page } = await reel.history({ limit: PAGE, before: last.at, before_id: last.id });
      setEvents((shown) => merge(shown ?? [], page));
      setMore(page.length === PAGE);
      setNow(Date.now());
    } catch (err) {
      toast.error(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const days = useMemo(() => {
    const out: { key: string; events: HistoryEvent[] }[] = [];
    for (const e of events ?? []) {
      const key = localDay(e.at);
      const last = out[out.length - 1];
      if (last && last.key === key) last.events.push(e);
      else out.push({ key, events: [e] });
    }
    return out;
  }, [events]);

  if (events === null) {
    if (failed) return <Empty picture="error" icon="warning" title="History did not load">{failed}</Empty>;
    return <Loading label="Loading history…" shape="rows" />;
  }
  if (events.length === 0) {
    return (
      <Empty picture="history" icon="timeline" title="Nothing has happened yet">
        Grabs, imports, upgrades and failures show here as they happen.
      </Empty>
    );
  }

  const today = dayKey(new Date(now));
  const yesterday = dayKey(new Date(now - DAY_MS));
  return (
    <div className="grid gap-4">
      {days.map((d) => (
        <section key={d.key} aria-label={dayHeading(d.key, today, yesterday)}>
          <h3 className="m-0 mb-1.5 text-[12.5px] font-semibold text-[var(--ink-2)]">{dayHeading(d.key, today, yesterday)}</h3>
          <ul className="reel-list m-0 list-none p-0">
            {d.events.map((e) => (
              <EventRow key={e.id} e={e} now={now} />
            ))}
          </ul>
        </section>
      ))}
      {more && (
        <div className="flex justify-center">
          <Button size="sm" variant="secondary" onClick={() => void older()} disabled={busy}>
            {busy ? 'Loading…' : 'Show older'}
          </Button>
        </div>
      )}
    </div>
  );
}
