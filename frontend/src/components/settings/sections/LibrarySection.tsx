/**
 * @file LibrarySection.tsx
 * @description Settings › Library (admins, Frameer's settings kit): first what is in the library (films, series,
 * episodes on disk, the size on disk and the free space per folder as statistics tiles, and the titles that need a
 * match), then the series and films folders, writing NFO files, how long replaced files are kept, the free-space margin
 * (library.keep_free_gb: imports stop below it) and warning (library.warn_free_gb: Health warns below it), and Scan now
 * with its progress and last result.
 * Rules: a scan runs on the server; while it runs its status is asked every 2 seconds and the numbers update when it
 * ends. Nothing on disk is deleted outright: replaced files are moved aside and purged after the days set here. A scan
 * needs TMDB (the server says so when it is not set up).
 * Used by: SettingsScreen.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { Group, Note, Row, StatTile, StatTiles, StatsGroup, SwitchRow, TextRow } from '@frameer/settings';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { ScanStatus } from '@/api/types';
import { ago, bytes } from '@/lib/format';
import { toast } from '@/stores/toast';
import { NumberRow, RowButton } from '../kit';
import { useLoad, usePoll, useSystemSettings } from '../store';
import { useUnsavedText } from '../unsaved';

const plural = (n: number, one: string, many: string) => `${n.toLocaleString()} ${n === 1 ? one : many}`;

function scanLine(s: ScanStatus): string {
  const counts = [plural(s.folders, 'folder', 'folders'), `${s.matched.toLocaleString()} matched`];
  if (s.needs_match) counts.push(`${s.needs_match.toLocaleString()} need a match`);
  if (s.new_files) counts.push(plural(s.new_files, 'new file', 'new files'));
  if (s.gone) counts.push(`${s.gone.toLocaleString()} gone`);
  return counts.join(' · ');
}

function ScanRow({ onFinished }: { onFinished: () => void }) {
  const [status, setStatus] = useState<ScanStatus | null>(null);
  const [starting, setStarting] = useState(false);
  // Whether the last answer was a running scan, so the end of one reloads the numbers once.
  const wasRunning = useRef(false);
  useEffect(() => {
    let live = true;
    reel.scanStatus().then(
      (s) => {
        if (!live) return;
        wasRunning.current = s.running;
        setStatus(s);
      },
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, []);
  const onData = useCallback(
    (s: ScanStatus) => {
      if (wasRunning.current && !s.running) onFinished();
      wasRunning.current = s.running;
      setStatus(s);
    },
    [onFinished],
  );
  usePoll(!!status?.running, reel.scanStatus, onData);

  const start = async () => {
    setStarting(true);
    try {
      const out = await reel.startScan();
      wasRunning.current = out.status.running;
      setStatus(out.status);
    } catch (err) {
      toast.error(messageOf(err));
    } finally {
      setStarting(false);
    }
  };

  let hint = 'Also runs every night.';
  if (status?.running) hint = `Scanning… ${scanLine(status)}`;
  else if (status?.error) hint = `The last scan stopped: ${status.error}`;
  else if (status?.finished) hint = `${ago(status.finished)}: ${scanLine(status)}`;

  return (
    <Row
      line="refresh"
      label="Scan the library"
      hint={
        <span aria-live="polite" className="whitespace-normal">
          {hint}
        </span>
      }
      control={
        <RowButton busy={starting || !!status?.running} onClick={() => void start()}>
          {status?.running ? 'Scanning…' : 'Scan now'}
        </RowButton>
      }
    />
  );
}

export function LibrarySection() {
  const { read, save, saveText, error } = useSystemSettings();
  const stats = useLoad(reel.libraryStats);
  const s = stats.data;
  const free = (k: 'series' | 'film') => (s?.free_bytes[k] !== undefined ? `${bytes(s.free_bytes[k] ?? 0)} free` : undefined);
  // Both folders on one disk show the same free space: one tile then.
  const freeSeries = s?.free_bytes.series;
  const freeFilms = s?.free_bytes.film;
  const oneDisk = freeSeries !== undefined && freeSeries === freeFilms;

  return (
    <div className="space-y-6">
      {error ? <Note role="alert">{error}</Note> : null}
      <StatsGroup title="In the library" foot={stats.error ? <span role="alert">{stats.error}</span> : undefined} testId="library-stats">
        <StatTiles columns={3} label="The library at a glance">
          <StatTile line="film" label="Films" value={s ? s.films.toLocaleString() : '…'} testId="stat-films" />
          <StatTile line="videos" label="Series" value={s ? s.series.toLocaleString() : '…'} hint={s ? plural(s.episodes_on_disk, 'episode on disk', 'episodes on disk') : undefined} testId="stat-series" />
          <StatTile line="database" label="On disk" value={s ? bytes(s.bytes) : '…'} hint={s ? plural(s.files, 'file', 'files') : undefined} testId="stat-size" />
          {oneDisk ? (
            <StatTile line="drive" label="Free" value={bytes(freeSeries ?? 0)} hint="On the library's disk" testId="stat-free" />
          ) : (
            <>
              {freeSeries !== undefined ? <StatTile line="drive" label="Free for series" value={bytes(freeSeries)} testId="stat-free-series" /> : null}
              {freeFilms !== undefined ? <StatTile line="drive" label="Free for films" value={bytes(freeFilms)} testId="stat-free-films" /> : null}
            </>
          )}
        </StatTiles>
      </StatsGroup>
      {s && s.needs_match > 0 ? (
        <Group label="Needs a match">
          <Row line="search" label={`${plural(s.needs_match, 'title needs', 'titles need')} a match`} hint="Reel found these folders but could not tell for sure which title they are." href="/series?filter=needs_match" />
        </Group>
      ) : null}

      <Group title="Folders" foot="Named the way Jellyfin and Kodi expect. Downloads are hard-linked in, not copied.">
        <TextRow line="videos" label="Series" hint={free('series') ?? 'One folder per series.'} value={read.str('library.series_root', '/data/media/tv')} useUnsaved={useUnsavedText} dirtyKey="library-series" onSave={(v) => saveText({ 'library.series_root': v })} />
        <TextRow line="film" label="Films" hint={free('film') ?? 'One folder per film.'} value={read.str('library.films_root', '/data/media/movies')} useUnsaved={useUnsavedText} dirtyKey="library-films" onSave={(v) => saveText({ 'library.films_root': v })} />
      </Group>

      <Group title="Files">
        <SwitchRow line="file" label="Write NFO files" hint="Details beside each title, for Kodi and Jellyfin." on={read.bool('library.write_nfo', true)} onChange={(v) => void save({ 'library.write_nfo': v })} />
        <NumberRow
          line="archive"
          label="Keep replaced files"
          hint="In .reel-replaced, then deleted."
          value={read.num('library.keep_replaced_days', 7)}
          min={0}
          max={365}
          unit="days"
          onCommit={(v) => void save({ 'library.keep_replaced_days': v })}
        />
      </Group>

      <Group title="Free space" foot="Below Keep free a download waits under Needs you until there is room; 0 turns the margin off.">
        <NumberRow line="drive" label="Keep free" hint="Imports stop below it." value={read.num('library.keep_free_gb', 20)} min={0} max={100000} step={10} unit="GB" onCommit={(v) => void save({ 'library.keep_free_gb': v })} />
        <NumberRow line="warning" label="Warn below" hint="Health warns below it." value={read.num('library.warn_free_gb', 100)} min={0} max={100000} step={10} unit="GB" onCommit={(v) => void save({ 'library.warn_free_gb': v })} />
      </Group>

      <Group title="Scan">
        <ScanRow onFinished={stats.reload} />
      </Group>
    </div>
  );
}
