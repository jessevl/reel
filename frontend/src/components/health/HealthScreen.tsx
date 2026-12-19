/**
 * @file HealthScreen.tsx
 * @description Settings › Health (admins): one card with the state of things in a sentence beside a clay picture (the
 * sofa when everything works, the broken screen when something needs you), when the checks last ran, and Check now;
 * then the checks by group (Storage, Downloads, Indexers, Services, Reel), each row with its state, what it found in
 * words, a short note on the right and a link to where it is fixed.
 * Rules: a problem seen once is shown quietly as "checked again before it counts" (the server's flap guard); only
 * confirmed problems colour the row and count in the bar. The page reads the report when it opens and every minute.
 * Used by: SettingsScreen (the "health" section).
 */
import { useEffect, useState } from 'react';
import { LineIcon, type LineName } from '@frameer/icons';
import { useIsMobile } from '@frameer/shell';
import type { HealthRow } from '@/api/types';
import { Page } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { EmptyPicture } from '@/components/pictures/LazyPictures';
import { Btn } from '@/components/settings/kit';
import { FixLink } from './FixLink';
import { fixOf } from './fix';
import { useHealthStore, useHealthSummary } from './store';
import { sinceWords } from './words';
import './health.css';

/** Re-renders every 30 s, so "2 minutes ago" stays true. */
function useNow(): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 30_000);
    return () => window.clearInterval(id);
  }, []);
  return now;
}

const ICON: Record<string, LineName> = { ok: 'check', warn: 'warning', bad: 'warning', pending: 'timer' };

function CheckRow({ row }: { row: HealthRow }) {
  const tone = row.pending ? 'pending' : row.state;
  const fix = row.state !== 'ok' || row.fix_label ? fixOf(row) : null;
  const stateWord = row.pending ? 'Checking again' : row.state === 'ok' ? 'Fine' : row.state === 'warn' ? 'Needs a look' : 'Needs you';
  return (
    <li className="hl-row" data-tone={tone}>
      <span className="hl-mark" aria-hidden="true">
        <LineIcon name={ICON[tone] ?? 'check'} size={15} inherit />
      </span>
      <div className="hl-text">
        <div className="hl-name">
          {row.name}
          <span className="sr-only">: {stateWord}.</span>
        </div>
        <p className="hl-sentence">
          {row.sentence}
          {row.pending ? <span className="hl-pending"> Seen once; Reel checks again before it counts.</span> : null}
        </p>
      </div>
      {fix || row.right ? (
        <div className="hl-right">
          {row.right ? <span>{row.right}</span> : null}
          {fix ? (
            <FixLink href={fix.href} className="hl-fix">
              {fix.label}
            </FixLink>
          ) : null}
        </div>
      ) : null}
    </li>
  );
}

export function HealthScreen() {
  const phone = useIsMobile();
  const { report, error, checking, load, checkNow } = useHealthStore();
  // Keeps the shared report fresh while the page is open.
  useHealthSummary();
  const now = useNow();
  useEffect(() => {
    void load();
  }, [load]);

  const s = report?.summary;
  const needs = s?.needs_you ?? 0;
  const checked = s?.checked_at ? sinceWords(s.checked_at, now) : '';
  const every = s?.every_minutes ? `every ${s.every_minutes} minutes` : '';
  const count = !s ? undefined : !s.checked_at ? 'Not checked yet' : needs > 0 ? `${needs} need${needs === 1 ? 's' : ''} you` : 'All fine';

  let body;
  if (!report) {
    body = error ? (
      <Empty picture="error" icon="warning" title="Health did not load" action={<Btn onClick={() => void load()}>Try again</Btn>}>
        {error}
      </Empty>
    ) : (
      <Loading label="Reading the checks…" />
    );
  } else {
    body = (
      <div className="hl-col">
        <section className="hl-summary" aria-live="polite">
          <EmptyPicture scene={needs > 0 ? 'error' : 'tonight'} className="hl-picture" />
          <div className="hl-summary-text">
            <h2>{s?.title}</h2>
            <p>{s?.sentence}</p>
            {checked ? <p className="hl-when">{`Checked ${checked}${every ? ` · ${every}` : ''}`}</p> : null}
          </div>
          <Btn icon="refresh" busy={checking} onClick={() => void checkNow()}>
            {checking ? 'Checking…' : 'Check now'}
          </Btn>
        </section>
        {error ? <p className="hl-error">{error}</p> : null}
        {report.groups.map((g) => (
          <section key={g.name} aria-labelledby={`hl-${g.name}`}>
            <h3 id={`hl-${g.name}`} className="hl-kicker">
              {g.name}
            </h3>
            <ul className="hl-card">
              {g.rows.map((r) => (
                <CheckRow key={r.id} row={r} />
              ))}
            </ul>
          </section>
        ))}
      </div>
    );
  }

  return (
    <Page
      title="Health"
      parent={{ label: 'Settings', href: '/settings' }}
      count={count}
      actions={!phone && checked ? <span className="hl-bar-note">Checked {checked}</span> : undefined}
      status={[`Health checks run every ${s?.every_minutes || 5} minutes`]}
      statusRight="A problem counts after two checks in a row"
      bleed
    >
      {body}
    </Page>
  );
}
