/**
 * @file CalendarScreen.tsx
 * @description Calendar (/calendar): episodes airing and films coming out (digitally or in cinemas), so the household
 * sees what will arrive and when. Agenda (a list of days) is the phone's only view and a choice on the desktop; Week
 * and Month are seven-column grids on the desktop. Previous and next move one period, Today comes back to this week;
 * "Only what I follow / Everything in the library" chooses the `all` flag.
 *
 * Rules: a period starts on a Monday. Agenda and Month show this week and the next four (five weeks, the default range)
 * and step five weeks; Week steps one. The view and the scope are remembered on the device. While the next period
 * loads the last one stays on screen, marked busy, instead of flashing a loading state; an answer for a period no
 * longer shown is dropped. A failed load shows the server's sentence in a toast and in place of the items.
 * Used by: routes/_app.calendar.
 */
import { useEffect, useState } from 'react';
import { LineIcon } from '@frameer/icons';
import { Segmented, type SegmentedOption } from '@frameer/components';
import { useIsMobile } from '@frameer/shell';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { CalendarItem } from '@/api/types';
import { Page } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { toast } from '@/stores/toast';
import { Agenda } from './Agenda';
import { addDays, isoDay, mondayOf, rangeLabel } from './dates';
import { DayGrid } from './DayGrid';

type View = 'agenda' | 'week' | 'month';
type Scope = 'following' | 'all';

const VIEWS: SegmentedOption<View>[] = [
  { id: 'agenda', label: 'Agenda', line: 'list' },
  { id: 'week', label: 'Week', line: 'columns' },
  { id: 'month', label: 'Month', line: 'grid3' },
];
const SCOPES: SegmentedOption<Scope>[] = [
  { id: 'following', label: 'Followed' },
  { id: 'all', label: 'Whole library' },
];

const VIEW_KEY = 'reel.calendar.view';
const SCOPE_KEY = 'reel.calendar.scope';

function stored<T extends string>(key: string, allowed: readonly T[], fallback: T): T {
  try {
    const v = window.localStorage.getItem(key);
    return allowed.find((a) => a === v) ?? fallback;
  } catch {
    return fallback;
  }
}

function remember(key: string, value: string) {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    // Private mode or a full store: the choice lasts for this visit only.
  }
}

interface Loaded {
  key: string;
  items: CalendarItem[];
  error: string;
}

const NAV = 'grid h-8 w-8 place-items-center rounded-full text-[var(--ink-2)] hover:bg-[var(--hover)] hover:text-[var(--ink)]';

export function CalendarScreen() {
  const phone = useIsMobile();
  // Today is read once per visit; the screen is rarely open across midnight, and Today brings it back anyway.
  const [today] = useState(() => isoDay(new Date()));
  const [anchor, setAnchor] = useState(() => mondayOf(today));
  const [chosen, setChosen] = useState<View>(() => stored(VIEW_KEY, ['agenda', 'week', 'month'], 'month'));
  const [scope, setScope] = useState<Scope>(() => stored(SCOPE_KEY, ['following', 'all'], 'following'));
  const [loaded, setLoaded] = useState<Loaded | null>(null);

  const view: View = phone ? 'agenda' : chosen;
  const weeks = view === 'week' ? 1 : 5;
  const from = anchor;
  const to = addDays(anchor, weeks * 7 - 1);
  const all = scope === 'all';
  const key = `${from}|${to}|${all}`;

  useEffect(() => {
    let alive = true;
    reel
      .calendar(from, to, all)
      .then(({ items }) => alive && setLoaded({ key, items, error: '' }))
      .catch((err: unknown) => {
        if (!alive) return;
        const message = messageOf(err);
        toast.error(message);
        setLoaded({ key, items: [], error: message });
      });
    return () => {
      alive = false;
    };
  }, [from, to, all, key]);

  const busy = loaded?.key !== key;
  const chooseScope = (s: Scope) => {
    setScope(s);
    remember(SCOPE_KEY, s);
  };
  const step = (dir: 1 | -1) => setAnchor((a) => addDays(a, dir * weeks * 7));
  const unit = weeks === 1 ? 'week' : 'five weeks';

  const toolbar = (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
      <div className="flex items-center gap-0.5">
        <button type="button" className={NAV} aria-label={`Previous ${unit}`} title={`Previous ${unit}`} onClick={() => step(-1)}>
          <LineIcon name="chevronleft" size={18} inherit />
        </button>
        <button
          type="button"
          className="h-8 rounded-full border border-[var(--line-2)] px-3 text-[12.5px] font-medium text-[var(--ink)] hover:bg-[var(--hover)] disabled:text-[var(--ink-2)] disabled:hover:bg-transparent"
          onClick={() => setAnchor(mondayOf(today))}
          disabled={anchor === mondayOf(today)}
        >
          Today
        </button>
        <button type="button" className={NAV} aria-label={`Next ${unit}`} title={`Next ${unit}`} onClick={() => step(1)}>
          <LineIcon name="chevronright" size={18} inherit />
        </button>
      </div>
      <h2 className="m-0 text-[15px] font-[620] tabular-nums" aria-live="polite">
        {rangeLabel(from, to)}
      </h2>
      <span className="hidden flex-1 md:block" />
      {!phone && (
        <Segmented
          label="View"
          options={VIEWS}
          value={chosen}
          onChange={(v) => {
            setChosen(v);
            remember(VIEW_KEY, v);
          }}
        />
      )}
      <Segmented
        label="Which titles"
        options={SCOPES}
        value={scope}
        onChange={chooseScope}
        className={phone ? 'w-full' : undefined}
      />
    </div>
  );

  let body;
  if (!loaded) {
    body = <Loading label="Loading the calendar…" shape="rows" />;
  } else if (loaded.error && !busy) {
    body = (
      <Empty picture="error" icon="warning" title="The calendar did not load">
        {loaded.error}
      </Empty>
    );
  } else if (view === 'agenda') {
    body =
      loaded.items.length === 0 && !busy ? (
        <Empty picture="calendar"
          icon="upcoming"
          title="Nothing in these weeks"
          action={
            all ? undefined : (
              <button type="button" className="text-[14px] font-medium text-[var(--coral-ink)]" onClick={() => chooseScope('all')}>
                Show everything in the library
              </button>
            )
          }
        >
          {all ? 'No episode airs and no film comes out between these dates.' : 'Nothing you follow airs or comes out between these dates.'}
        </Empty>
      ) : (
        <Agenda items={loaded.items} today={today} />
      );
  } else {
    body = <DayGrid from={from} weeks={weeks} items={loaded.items} today={today} />;
  }

  const count = loaded && !busy ? loaded.items.length : undefined;
  return (
    <Page
      title="Calendar"
      count={count === undefined ? undefined : `${count} ${count === 1 ? 'item' : 'items'}`}
      status={[rangeLabel(from, to)]}
      statusRight={all ? 'Everything in the library' : 'Only what you follow'}
    >
      {toolbar}
      <div aria-busy={busy} className={busy ? 'opacity-60 transition-opacity' : 'transition-opacity'}>
        {body}
      </div>
    </Page>
  );
}
