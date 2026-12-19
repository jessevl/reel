/**
 * @file TonightScreen.tsx
 * @description Tonight (/), the home: what to watch and what is on its way. The hero greets and offers the one
 * thing to watch next beside the clay living room; Continue watching holds the rest of what was started, then the next
 * episodes (wide cards that start playback); New in your library (posters that start playback); Arriving (downloads
 * and wanted titles, with a link to Activity) beside Coming this week on a wide screen. Progress and Next up are the signed-in person's own; the rest
 * is the household's.
 * Rules it holds: refreshes every 30 s while the tab is visible (and at once when it comes back); rows with nothing
 * in them are left out; a new install gets one clear way in (set up the services, then Discover) instead of five
 * empty rows; a service that is not set up yet is said above the shelves too, and for admins one line says when
 * Reel's health checks found something that needs them (HealthLine).
 * Used by: routes/_app.index.
 */
import { useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { openSearch } from '@/components/search/searchStore';
import { Button } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { useIsMobile } from '@frameer/shell';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { LibraryStats, Tonight } from '@/api/types';
import { Page, Row } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { useLive } from '@/components/title/live';
import { bytes } from '@/lib/format';
import { useAuth } from '@/stores/auth';
import { NewPoster, WatchCard } from './Cards';
import { missingSetup, useHealth } from './health';
import { ArrivingList, UpcomingList } from './Lists';
import { SetupCard } from './Setup';
import { HealthLine } from '@/components/health/HealthLine';
import { TonightHero } from './Hero';
import { Shelf } from '@/components/ui/Shelf';
import './tonight.css';

const EVERY = 30_000;

function todayLine(): string {
  return new Date().toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long' });
}

/** "142 series · 611 films · 4.2 TB free". */
function statsLine(s: LibraryStats | null): string {
  if (!s) return '';
  const parts = [`${s.series} series`, `${s.films} ${s.films === 1 ? 'film' : 'films'}`];
  const free = Object.values(s.free_bytes).filter((n): n is number => typeof n === 'number' && n > 0);
  if (free.length > 0) parts.push(`${bytes(Math.min(...free))} free`);
  return parts.join(' · ');
}

function isEmpty(t: Tonight): boolean {
  return !t.continue.length && !t.next_up.length && !t.arriving.length && !t.new.length && !t.upcoming.length;
}

export function TonightScreen() {
  const live = useLive(() => reel.tonight(), EVERY);
  const health = useHealth();
  const me = useAuth((s) => s.me);
  const admin = !!me?.person.admin;
  const [date] = useState(todayLine);
  const [stats, setStats] = useState<LibraryStats | null>(null);

  useEffect(() => {
    let alive = true;
    reel
      .libraryStats()
      .then((s) => alive && setStats(s))
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, []);

  const t = live.data;
  // A phone's header already has the Search icon.
  const phone = useIsMobile();
  const searchAction = (
    <button type="button" onClick={() => openSearch()} className="tn-bar-btn">
      <LineIcon name="search" size={16} inherit />
      Search or add
    </button>
  );

  let body;
  if (!t) {
    body = live.error ? (
      <Empty picture="error" icon="warning" title="Tonight did not load" action={<Button size="sm" variant="secondary" onClick={() => void live.reload()}>Try again</Button>}>
        {messageOf(live.error)}
      </Empty>
    ) : (
      <Loading shape="shelves" />
    );
  } else if (isEmpty(t)) {
    body = (
      <>
        <TonightHero t={t} name={me?.person.name} />
        {health && missingSetup(health) && <SetupCard health={health} admin={admin} compact={false} />}
      </>
    );
  } else {
    const name = me?.person.name;
    // The first item is the hero's; the row holds the rest of what was started, then the next episodes.
    const watch = [...t.continue.map((i) => ({ i, resume: true })), ...t.next_up.map((i) => ({ i, resume: false }))];
    const rest = watch.slice(1);
    body = (
      <>
        <TonightHero t={t} name={name} />
        {health && missingSetup(health) && <SetupCard health={health} admin={admin} compact />}
        {admin && <HealthLine />}
        {rest.length > 0 && (
          <Row title="Continue watching" note={t.next_up.length ? 'Started, then the next episodes' : undefined}>
            <Shelf size="wide" label="Continue watching">
              {rest.map(({ i, resume }) => (
                <WatchCard key={`${i.title_id}-${i.episode_id}-${resume ? 'r' : 'n'}`} item={i} resume={resume} />
              ))}
            </Shelf>
          </Row>
        )}
        {t.new.length > 0 && (
          <Row title="New in your library" note="The last two weeks">
            <Shelf label="New in your library">
              {t.new.map((i) => (
                <NewPoster key={`${i.title_id}-${i.file_id}`} item={i} />
              ))}
            </Shelf>
          </Row>
        )}
        {(t.arriving.length > 0 || t.upcoming.length > 0) && (
          <div className="tn-pair">
            {t.arriving.length > 0 && (
              <Row
                title="Arriving"
                note={
                  <Link to="/activity" className="tn-note-link">
                    Activity
                  </Link>
                }
              >
                <ArrivingList cards={t.arriving} />
              </Row>
            )}
            {t.upcoming.length > 0 && (
              <Row
                title="Coming this week"
                note={
                  <Link to="/calendar" className="tn-note-link">
                    Calendar
                  </Link>
                }
              >
                <UpcomingList items={t.upcoming} />
              </Row>
            )}
          </div>
        )}
      </>
    );
  }

  return (
    <Page title="Tonight" count={date} actions={phone ? undefined : searchAction} statusRight={statsLine(stats)}>
      <div className="tn-root">{body}</div>
    </Page>
  );
}
