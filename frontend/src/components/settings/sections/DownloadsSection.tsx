/**
 * @file DownloadsSection.tsx
 * @description Settings › Downloads (admins, Frameer's settings kit): first the statistics (downloading now with
 * SABnzbd's speed, what needs someone, what is left in the downloads folder, and downloads finished over 14 days with a
 * line per day), then SABnzbd's address and API key with a Test (its version, its categories and its finished-downloads
 * folder), the categories Reel files series and films under, the path mapping for when SABnzbd sees the download folder
 * elsewhere, and how hard Reel looks: how often it reads the indexers' newest releases, how many tries a missing
 * episode or film gets per week, and how many missing ones it searches per day.
 * Rules: the indexers ask for no more than one look per 10 minutes, so that is the minimum. A category SABnzbd does
 * not know is pointed out after a Test, since SABnzbd would file those downloads under its default instead. The numbers
 * come from /activity, /downloads/leftovers and /downloads/stats.
 * Used by: SettingsScreen.
 */
import { useState } from 'react';
import { Group, Note, Row, StatTile, StatTiles, StatsGroup, TextRow } from '@frameer/settings';
import { reel } from '@/api/reel';
import { bytes, day, eta } from '@/lib/format';
import { NumberRow, SecretRow, TestRow } from '../kit';
import { useLoad, useSystemSettings } from '../store';
import { useUnsavedText } from '../unsaved';

const n = (v: number) => v.toLocaleString();

function DownloadStatistics() {
  const activity = useLoad(reel.activity);
  const leftovers = useLoad(reel.leftovers);
  const stats = useLoad(reel.downloadStats);
  const a = activity.data;
  const left = leftovers.data?.leftovers ?? null;
  const days = stats.data?.days ?? [];
  const finished = days.reduce((sum, d) => sum + d.finished, 0);
  const finishedBytes = days.reduce((sum, d) => sum + d.bytes, 0);
  const failed = days.reduce((sum, d) => sum + d.failed, 0);
  const sab = a?.sabnzbd;
  const speed = sab?.ok ? (sab.paused ? 'SABnzbd is paused' : sab.speed_bytes ? `${bytes(sab.speed_bytes)}/s${sab.time_left_seconds ? `, ${eta(sab.time_left_seconds)}` : ''}` : 'Nothing moving') : sab?.configured ? 'SABnzbd does not answer' : 'SABnzbd is not set up';
  return (
    <StatsGroup title="Downloads" foot={activity.error || stats.error ? <span role="alert">{activity.error || stats.error}</span> : undefined} testId="download-stats">
      <StatTiles columns={4} label="Downloads at a glance">
        <StatTile line="download" label="Downloading" value={a ? n(a.active.length) : '…'} hint={a ? speed : undefined} testId="stat-active" />
        <StatTile line="alert" label="Needs you" value={a ? n(a.needs_you.length) : '…'} hint="In Activity" testId="stat-needs-you" />
        <StatTile line="folder" label="Left in downloads" value={left ? n(left.length) : leftovers.error ? '–' : '…'} hint={left ? bytes(left.reduce((sum, l) => sum + l.size, 0)) : undefined} testId="stat-leftovers" />
        <StatTile
          line="checkcircle"
          label="Finished, 14 days"
          value={stats.data ? n(finished) : '…'}
          hint={stats.data ? `${bytes(finishedBytes)}${failed ? ` · ${n(failed)} failed` : ''}` : undefined}
          trend={days.length > 1 ? { label: 'Downloads finished per day', points: days.map((d) => ({ at: day(d.day), value: d.finished })) } : undefined}
          testId="stat-finished"
        />
      </StatTiles>
    </StatsGroup>
  );
}

export function DownloadsSection() {
  const { read, save, saveText, error } = useSystemSettings();
  const [sabCats, setSabCats] = useState<string[] | null>(null);
  const seriesCat = read.str('sabnzbd.category_series', 'reel-series');
  const filmsCat = read.str('sabnzbd.category_films', 'reel-films');
  const missing = sabCats ? [seriesCat, filmsCat].filter((c) => c && !sabCats.includes(c)) : [];
  const configured = read.str('sabnzbd.url') !== '' && read.isSet('sabnzbd.api_key');
  const text = (key: string) => (v: string) => saveText({ [key]: v });

  return (
    <div className="space-y-6">
      {error ? <Note role="alert">{error}</Note> : null}
      <DownloadStatistics />

      <Group title="SABnzbd">
        <TextRow line="link" label="Address" hint="With http:// and the port." value={read.str('sabnzbd.url')} placeholder="http://sabnzbd:8080" type="url" allowEmpty useUnsaved={useUnsavedText} dirtyKey="sab-url" onSave={text('sabnzbd.url')} />
        <SecretRow label="API key" hint="Config › General › Security in SABnzbd." isSet={read.isSet('sabnzbd.api_key')} required onSave={(v) => saveText({ 'sabnzbd.api_key': v })} />
        <TestRow
          label="Check the connection"
          hint="Uses the address and key as saved."
          disabled={!configured}
          run={async () => {
            const out = await reel.testSAB();
            setSabCats(out.categories);
            const cats = out.categories.length ? out.categories.join(', ') : 'none';
            return `SABnzbd ${out.version} · categories: ${cats}${out.complete_dir ? ` · finished downloads in ${out.complete_dir}` : ''}`;
          }}
        />
      </Group>

      <Group
        title="Categories"
        foot={
          missing.length > 0 ? (
            <span role="alert">
              SABnzbd has no category named {missing.join(' or ')}. Add it in SABnzbd under Config › Categories, or SABnzbd files those downloads under its default.
            </span>
          ) : undefined
        }
      >
        <TextRow line="videos" label="Series" hint="The SABnzbd category for series." value={seriesCat} useUnsaved={useUnsavedText} dirtyKey="sab-cat-series" onSave={text('sabnzbd.category_series')} />
        <TextRow line="film" label="Films" hint="The SABnzbd category for films." value={filmsCat} useUnsaved={useUnsavedText} dirtyKey="sab-cat-films" onSave={text('sabnzbd.category_films')} />
      </Group>

      <Group title="Path mapping" foot="Only when SABnzbd sees the download folder under another path than Reel. Under Yard both see /data: leave both empty.">
        <TextRow line="folder" label="SABnzbd's path" value={read.str('sabnzbd.path_from')} placeholder="/downloads" allowEmpty useUnsaved={useUnsavedText} dirtyKey="sab-path-from" onSave={text('sabnzbd.path_from')} />
        <TextRow line="folder" label="Reel's path" value={read.str('sabnzbd.path_to')} placeholder="/data/downloads" allowEmpty useUnsaved={useUnsavedText} dirtyKey="sab-path-to" onSave={text('sabnzbd.path_to')} />
      </Group>

      <Group title="Searching" foot="Each search costs indexer calls; the daily limits on Indexers are never exceeded.">
        <NumberRow
          line="recent"
          label="Look for new releases every"
          hint="Indexers ask for 10 minutes or more."
          value={read.num('acquire.rss_minutes', 15)}
          min={10}
          max={1440}
          step={5}
          unit="min"
          onCommit={(v) => void save({ 'acquire.rss_minutes': v })}
        />
        <NumberRow line="repeat" label="Tries per week" hint="Then the title shows under Needs you." value={read.num('acquire.max_tries', 3)} min={1} max={20} onCommit={(v) => void save({ 'acquire.max_tries': v })} />
        <NumberRow
          line="search"
          label="Missing titles searched per day"
          hint="Spread over the day."
          value={read.num('acquire.missing_per_day', 40)}
          min={0}
          max={1000}
          step={10}
          onCommit={(v) => void save({ 'acquire.missing_per_day': v })}
        />
      </Group>
      <Group label="Activity">
        <Row line="activity" label="Open Activity" hint="What is downloading, and what needs you." href="/activity" />
      </Group>
    </div>
  );
}
