/**
 * @file IndexersSection.tsx
 * @description Settings › Indexers (admins, Frameer's settings kit): first the statistics (how many work, today's calls
 * and downloads with a line per day over 14 days, and each indexer's calls over those days as bars), then the Newznab
 * indexers Reel searches, each with its health (working,
 * failing with the last error, or off), today's use against its daily limits, an on/off switch, Test and Edit; and
 * Add an indexer. The dialog holds the address, API path, key, the Newznab categories for series and films, the
 * priority and the daily limits; removing an indexer is in it too, asked first.
 * Rules: a new indexer is tested before it can be added (Add is enabled once Test passed for exactly what is typed).
 * The key is never shown: an indexer says whether it has one, and a typed key replaces it. A lower priority number is
 * preferred when two releases are otherwise equal. A limit of 0 means none.
 * Used by: SettingsScreen.
 */
import { useState } from 'react';
import { StatusWord } from '@frameer/components/ui';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { Indexer } from '@/api/types';
import { ago, day, stamp } from '@/lib/format';
import { toast } from '@/stores/toast';
import { Group, Note, Row, StatBars, StatTile, StatTiles, StatsGroup, Switch } from '@frameer/settings';
import { Btn, Confirm, Dialog, Field, FormError, RowButton, RowButtons } from '../kit';
import { useLoad, useSaving } from '../store';

const parseCats = (s: string): number[] =>
  s
    .split(/[\s,]+/)
    .map((x) => Number(x))
    .filter((n) => Number.isInteger(n) && n > 0);

const intOr = (s: string, def: number) => {
  const n = Number(s);
  return s.trim() !== '' && Number.isFinite(n) ? Math.max(0, Math.round(n)) : def;
};

interface Draft {
  name: string;
  url: string;
  apiPath: string;
  key: string;
  seriesCats: string;
  filmCats: string;
  priority: string;
  apiLimit: string;
  grabLimit: string;
}

function draftOf(ix: Indexer | null): Draft {
  return {
    name: ix?.name ?? '',
    url: ix?.url ?? '',
    apiPath: ix?.api_path || '/api',
    key: '',
    seriesCats: (ix?.series_cats ?? [5000]).join(', '),
    filmCats: (ix?.film_cats ?? [2000]).join(', '),
    priority: String(ix?.priority ?? 25),
    apiLimit: String(ix?.daily_api_limit ?? 0),
    grabLimit: String(ix?.daily_grab_limit ?? 0),
  };
}

/** Add (indexer null) or edit an indexer. Mounted fresh each time it opens, so its draft starts from the indexer. */
function IndexerDialog({ indexer, onClose, onSaved, onRemoved }: { indexer: Indexer | null; onClose: () => void; onSaved: (ix: Indexer) => void; onRemoved: (id: string) => void }) {
  const editing = indexer !== null;
  const [d, setD] = useState<Draft>(() => draftOf(indexer));
  const [tested, setTested] = useState('');
  const [testing, setTesting] = useState(false);
  const [testNote, setTestNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [removing, setRemoving] = useState(false);
  const set = (k: keyof Draft) => (e: { target: { value: string } }) => setD((x) => ({ ...x, [k]: e.target.value }));
  const signature = `${d.url.trim()}|${d.apiPath.trim()}|${d.key.trim()}`;

  const test = async () => {
    setTesting(true);
    setError('');
    setTestNote('');
    try {
      await reel.testNewIndexer({ url: d.url.trim(), api_path: d.apiPath.trim(), api_key: d.key.trim() });
      setTested(signature);
      setTestNote('The indexer answered.');
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setTesting(false);
    }
  };

  const body = () => ({
    name: d.name.trim(),
    url: d.url.trim(),
    api_path: d.apiPath.trim(),
    series_cats: parseCats(d.seriesCats),
    film_cats: parseCats(d.filmCats),
    priority: Math.min(50, Math.max(1, intOr(d.priority, 25))),
    daily_api_limit: intOr(d.apiLimit, 0),
    daily_grab_limit: intOr(d.grabLimit, 0),
  });

  const submit = async () => {
    setBusy(true);
    setError('');
    try {
      const key = d.key.trim();
      const out = editing ? await reel.updateIndexer(indexer.id, { ...body(), ...(key ? { api_key: key } : {}) }) : await reel.addIndexer({ ...body(), api_key: key });
      onSaved(out);
      onClose();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const canAdd = d.name.trim() !== '' && d.url.trim() !== '' && d.key.trim() !== '' && tested === signature;
  const canSave = d.name.trim() !== '' && d.url.trim() !== '';

  return (
    <>
      <Dialog
        open
        title={editing ? `Edit ${indexer.name}` : 'Add an indexer'}
        onClose={onClose}
        size="lg"
        footer={
          <>
            {editing ? (
              <Btn variant="danger" className="mr-auto" onClick={() => setRemoving(true)}>
                Remove
              </Btn>
            ) : null}
            <Btn onClick={onClose}>Cancel</Btn>
            {editing ? (
              <Btn variant="primary" busy={busy} disabled={!canSave} onClick={() => void submit()}>
                Save
              </Btn>
            ) : (
              <Btn variant="primary" busy={busy} disabled={!canAdd} onClick={() => void submit()} title={canAdd ? undefined : 'Test the indexer first'}>
                Add
              </Btn>
            )}
          </>
        }
      >
        <Field label="Name" value={d.name} onChange={set('name')} placeholder="My indexer" />
        <div className="reel-st-grid2">
          <Field label="Address" type="url" mono value={d.url} onChange={set('url')} placeholder="https://api.indexer.example" hint="With https://, without the API path." />
          <Field label="API path" mono value={d.apiPath} onChange={set('apiPath')} hint="Almost always /api." />
        </div>
        <Field
          label="API key"
          type="password"
          mono
          autoComplete="new-password"
          value={d.key}
          onChange={set('key')}
          placeholder={editing && indexer.has_key ? 'Set: paste a new one to replace it' : 'From your account page on the indexer'}
        />
        <div className="reel-st-line">
          <Btn icon="checkcircle" busy={testing} disabled={!d.url.trim() || (!editing && !d.key.trim()) || (editing && !d.key.trim())} onClick={() => void test()}>
            {testing ? 'Testing…' : 'Test'}
          </Btn>
          <span role="status" aria-live="polite" className="text-[12.5px]">
            {testNote && tested === signature ? <StatusWord tone="ok">{testNote}</StatusWord> : null}
            {editing && !d.key.trim() ? <span className="reel-muted">To test a changed address here, paste the key too; or Save and use Test in the list.</span> : null}
          </span>
        </div>
        <div className="reel-st-grid2">
          <Field label="Series categories" mono value={d.seriesCats} onChange={set('seriesCats')} hint="Newznab numbers, comma separated. 5000 is all TV." />
          <Field label="Film categories" mono value={d.filmCats} onChange={set('filmCats')} hint="2000 is all films." />
        </div>
        <div className="reel-st-grid3">
          <Field label="Priority" type="number" min={1} max={50} value={d.priority} onChange={set('priority')} hint="1 to 50. Lower is preferred when releases are equal." />
          <Field label="Calls per day" type="number" min={0} value={d.apiLimit} onChange={set('apiLimit')} hint="Your plan's API limit. 0 is no limit." />
          <Field label="Downloads per day" type="number" min={0} value={d.grabLimit} onChange={set('grabLimit')} hint="Your plan's grab limit. 0 is no limit." />
        </div>
        <FormError>{error}</FormError>
      </Dialog>
      {editing ? (
        <Confirm
          open={removing}
          title={`Remove ${indexer.name}?`}
          confirmLabel="Remove"
          onClose={() => setRemoving(false)}
          onConfirm={async () => {
            await reel.removeIndexer(indexer.id);
            onRemoved(indexer.id);
            onClose();
          }}
        >
          <p>Reel stops searching it. What it already downloaded stays.</p>
        </Confirm>
      ) : null}
    </>
  );
}

function usageLine(ix: Indexer): string {
  const api = ix.daily_api_limit > 0 ? `${ix.usage.api} of ${ix.daily_api_limit} calls` : `${ix.usage.api} calls`;
  const grabs = ix.daily_grab_limit > 0 ? `${ix.usage.grabs} of ${ix.daily_grab_limit} downloads` : `${ix.usage.grabs} downloads`;
  return `Today ${api}, ${grabs}`;
}

function health(ix: Indexer) {
  if (ix.health === 'disabled') return <StatusWord tone="quiet">Off</StatusWord>;
  if (ix.health === 'failing') return <StatusWord tone="bad">Failing</StatusWord>;
  return <StatusWord tone="ok">Working</StatusWord>;
}

/** The numbers over every indexer: working ones, today's use, a line per day and the calls per indexer. */
function IndexerStatistics({ list }: { list: Indexer[] }) {
  const stats = useLoad(reel.downloadStats);
  const per = stats.data?.indexers ?? [];
  const days = per[0]?.days.map((d) => d.day) ?? [];
  const total = (k: 'api' | 'grabs') => days.map((d, i) => ({ at: day(d), value: per.reduce((sum, ix) => sum + (ix.days[i]?.[k] ?? 0), 0) }));
  const working = list.filter((ix) => ix.health === 'ok').length;
  const calls = list.reduce((sum, ix) => sum + ix.usage.api, 0);
  const grabs = list.reduce((sum, ix) => sum + ix.usage.grabs, 0);
  const bars = per.map((ix) => ({ id: ix.id, label: ix.name, value: ix.days.reduce((sum, d) => sum + d.api, 0), hint: `${ix.days.reduce((sum, d) => sum + d.grabs, 0).toLocaleString()} downloads` }));
  return (
    <div className="space-y-4">
      <StatsGroup title="Use" foot={stats.error ? <span role="alert">{stats.error}</span> : undefined} testId="indexer-stats">
        <StatTiles columns={3} label="Indexers at a glance">
          <StatTile line="server" label="Working" value={`${working} of ${list.length}`} hint={list.length - working > 0 ? `${list.length - working} off or failing` : 'All answering'} testId="stat-working" />
          <StatTile line="search" label="Calls today" value={calls.toLocaleString()} trend={days.length > 1 ? { label: 'Calls per day', points: total('api') } : undefined} testId="stat-calls" />
          <StatTile line="download" label="Downloads today" value={grabs.toLocaleString()} trend={days.length > 1 ? { label: 'Downloads per day', points: total('grabs') } : undefined} testId="stat-grabs" />
        </StatTiles>
      </StatsGroup>
      {bars.length > 1 ? (
        <StatsGroup title="Calls, 14 days">
          <StatBars label="Calls per indexer over 14 days" bars={bars} />
        </StatsGroup>
      ) : null}
    </div>
  );
}

export function IndexersSection() {
  const { data, error, setData, reload } = useLoad(reel.indexers);
  const saving = useSaving();
  const [editing, setEditing] = useState<Indexer | 'new' | null>(null);
  const [testingId, setTestingId] = useState('');
  // When the page opened: a rest that ended before then is not shown (the server keeps the last end time).
  const [openedAt] = useState(() => Date.now());
  const list = data?.indexers ?? [];
  const replace = (ix: Indexer) => setData({ indexers: list.some((x) => x.id === ix.id) ? list.map((x) => (x.id === ix.id ? ix : x)) : [...list, ix] });

  const test = async (ix: Indexer) => {
    setTestingId(ix.id);
    try {
      replace(await reel.testIndexer(ix.id));
      toast(`${ix.name} answered.`);
    } catch (err) {
      toast.error(`${ix.name}: ${messageOf(err)}`);
      reload(); // the failed test is recorded as the indexer's last error
    } finally {
      setTestingId('');
    }
  };

  return (
    <div className="space-y-6">
      {error ? <Note role="alert">{error}</Note> : null}
      {list.length > 0 ? <IndexerStatistics list={list} /> : null}
      <Group
        title="Indexers"
        action={<RowButton onClick={() => setEditing('new')}>Add an indexer</RowButton>}
        foot="Reel reads each indexer's newest releases every few minutes and searches them for what is missing, within the daily limits. One that keeps failing rests a while."
      >
        {data && list.length === 0 ? <Row line="server" label="No indexers yet." hint="Reel needs at least one to find releases." /> : null}
        {list.map((ix) => {
          const paused = stamp(ix.disabled_until);
          return (
            <Row
              key={ix.id}
              line="server"
              label={ix.name}
              hint={
                <span className="flex flex-col whitespace-normal">
                  <span>
                    {health(ix)} · {usageLine(ix)} · priority {ix.priority}
                    {!ix.has_key ? ' · no API key' : ''}
                  </span>
                  <span className="truncate font-mono text-[12px]">{ix.url}</span>
                  {ix.health === 'failing' && ix.last_error ? (
                    <span className="text-[var(--hue-red-ink)]">
                      {ix.last_error}
                      {ix.failing_since ? ` (since ${ago(ix.failing_since)})` : ''}
                    </span>
                  ) : null}
                  {paused && paused.getTime() > openedAt ? <span>Resting until {paused.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</span> : null}
                </span>
              }
              stack
              control={
                <RowButtons>
                  <Switch
                    on={ix.enabled}
                    label={`Use ${ix.name}`}
                    onChange={async (enabled) => {
                      const out = await saving(() => reel.updateIndexer(ix.id, { enabled }));
                      if (out) replace(out);
                    }}
                  />
                  <RowButton busy={testingId === ix.id} onClick={() => void test(ix)} aria-label={`${testingId === ix.id ? 'Testing' : 'Test'} ${ix.name}`}>
                    {testingId === ix.id ? 'Testing…' : 'Test'}
                  </RowButton>
                  <RowButton onClick={() => setEditing(ix)} aria-label={`Edit ${ix.name}`}>
                    Edit
                  </RowButton>
                </RowButtons>
              }
            />
          );
        })}
      </Group>
      {editing !== null ? (
        <IndexerDialog
          indexer={editing === 'new' ? null : editing}
          onClose={() => setEditing(null)}
          onSaved={(ix) => {
            replace(ix);
            toast(editing === 'new' ? `${ix.name} was added.` : `${ix.name} was saved.`);
          }}
          onRemoved={(id) => setData({ indexers: list.filter((x) => x.id !== id) })}
        />
      ) : null}
    </div>
  );
}
