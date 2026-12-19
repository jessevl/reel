/**
 * @file ImportFilesSection.tsx
 * @description Settings › Import files (admins): bring films and episodes in from a folder outside the library. The
 * folder field with "Choose folder…" (a folder browser on the server) and Look; while Reel reads the folder, its
 * progress; then the counts as a filter (All, Matched, Unsure, Not matched, Already here), the table of files with what
 * Reel thinks each one is, rows that open "Which title is this?", and the adopt bar (how many, what will happen, Link or
 * copy | Move, Adopt). After adopting: what happened to each file and links to the titles.
 * Rules: nothing changes until Adopt. Matched files start ticked; unsure, not matched and already-here files start
 * unticked, and ticking an already-here file replaces the file in the library (the old one is kept aside). Titles new
 * to the library are added without following them, so nothing downloads. Link or copy keeps the originals; Move takes
 * them away (a copy across disks is checked before the original is deleted). Scans and adoptions run on the server
 * and are asked about every 1.5 seconds; leaving the page and coming back, or restarting Reel, shows the last scan and adoption again (the server keeps them).
 * `?path=` in the address (Activity's "Match by hand") fills the folder in and starts the scan.
 * Used by: SettingsScreen.
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useSearch } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';
import { Segmented } from '@frameer/components/ui';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { AdoptRequestItem, HandItem, HandJob, HandStatus } from '@/api/types';
import { Empty } from '@/components/ui/Empty';
import { KEYS } from '@/lib/storage-keys';
import { Note } from '@frameer/settings';
import { Btn, FormError } from '../kit';
import { usePoll } from '../store';
import { FileRow, FolderDialog, Results } from './ImportFilesParts';
import { adoptable, effective, STATUS_WORD, type Choice, type Effective } from './importFilesModel';
import './importFiles.css';

type Filter = 'all' | HandStatus;
const FILTERS: HandStatus[] = ['matched', 'unsure', 'not_matched', 'already_here'];
const PAGE = 200;

// The last scan and adoption of this visit, so moving to another section and back shows them again.
const last = new Map<'scan' | 'adopt', string>();

const plural = (n: number, one: string, many: string) => `${n.toLocaleString()} ${n === 1 ? one : many}`;

function readLine(job: HandJob): string {
  const secs = job.seconds < 1 ? 'in under a second' : `in ${plural(Math.round(job.seconds), 'second', 'seconds')}`;
  const subs = job.subtitle_files ? ` and ${plural(job.subtitle_files, 'subtitle', 'subtitles')}` : '';
  return `Read ${plural(job.videos, 'video file', 'video files')}${subs} ${secs}`;
}

/** Which files start ticked: the ones Reel is sure of. */
function defaults(items: HandItem[]): Record<string, boolean> {
  const out: Record<string, boolean> = {};
  for (const it of items) out[it.id] = it.status === 'matched' && adoptable(effective(it, undefined));
  return out;
}

function savedPath(): string {
  try {
    return localStorage.getItem(KEYS.importFilesPath) ?? '';
  } catch {
    return '';
  }
}

export function ImportFilesSection() {
  // `?path=` (Activity's Match by hand): that folder is filled in and read at once.
  const asked = useSearch({ strict: false }).path;
  const [path, setPath] = useState(() => asked ?? savedPath());
  const [scan, setScan] = useState<HandJob | null>(null);
  const [adopt, setAdopt] = useState<HandJob | null>(null);
  const [checked, setChecked] = useState<Record<string, boolean>>({});
  const [choices, setChoices] = useState<Record<string, Choice>>({});
  const [open, setOpen] = useState<string | null>(null);
  const [filter, setFilter] = useState<Filter>('all');
  const [mode, setMode] = useState<'link' | 'move'>('link');
  const [shown, setShown] = useState(PAGE);
  const [folderOpen, setFolderOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const lastSeen = useRef<HandJob | null>(null);
  const takeScan = useCallback((j: HandJob) => {
    // A scan that has just finished: tick what Reel is sure of.
    const prev = lastSeen.current;
    if (!j.running && (!prev || prev.id !== j.id || prev.running)) setChecked(defaults(j.items));
    lastSeen.current = j;
    setScan(j);
  }, []);

  // Coming back to the page: the last scan and adoption, when the server still has them.
  useEffect(() => {
    let live = true;
    const scanId = last.get('scan');
    const adoptId = last.get('adopt');
    if (!scanId && !adoptId && !asked)
      // A fresh visit (or a restart): the server's last scan, and the adoption after it.
      reel.importFilesLast().then(
        ({ scan: sc, adopt: ad }) => {
          if (!live) return;
          if (sc) {
            last.set('scan', sc.id);
            if (sc.path) setPath((p) => p || (sc.path ?? ''));
            takeScan(sc);
          }
          if (ad) {
            last.set('adopt', ad.id);
            setAdopt(ad);
          }
        },
        () => undefined,
      );
    if (scanId && !asked)
      reel.importFilesScanStatus(scanId).then(
        (j) => live && takeScan(j),
        () => undefined,
      );
    if (adoptId && !asked)
      reel.importFilesAdoptStatus(adoptId).then(
        (j) => live && setAdopt(j),
        () => undefined,
      );
    return () => {
      live = false;
    };
  }, [takeScan, asked]);

  const scanId = scan?.id ?? '';
  const pollScan = useCallback(() => reel.importFilesScanStatus(scanId), [scanId]);
  usePoll(!!scan?.running, pollScan, takeScan, 1500);
  const adoptId = adopt?.id ?? '';
  const pollAdopt = useCallback(() => reel.importFilesAdoptStatus(adoptId), [adoptId]);
  usePoll(!!adopt?.running, pollAdopt, setAdopt, 1500);

  const look = async (where = path) => {
    const p = where.trim();
    setBusy(true);
    setError('');
    try {
      const j = await reel.importFilesScan(p);
      last.set('scan', j.id);
      last.delete('adopt');
      try {
        localStorage.setItem(KEYS.importFilesPath, p);
      } catch {
        // A private window: the field just starts empty next time.
      }
      setAdopt(null);
      setChoices({});
      setOpen(null);
      setFilter('all');
      setShown(PAGE);
      lastSeen.current = null;
      takeScan(j);
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const started = useRef(false);
  useEffect(() => {
    if (asked && !started.current) {
      started.current = true;
      void look(asked);
    }
    // Once per visit: the folder asked for in the address starts one scan.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [asked]);

  const items = useMemo(() => (scan && !scan.running ? scan.items : []), [scan]);
  const effs = useMemo(() => {
    const m = new Map<string, Effective>();
    for (const it of items) m.set(it.id, effective(it, choices[it.id]));
    return m;
  }, [items, choices]);
  const counts = useMemo(() => {
    const c: Record<HandStatus, number> = {
      matched: 0,
      unsure: 0,
      not_matched: 0,
      already_here: 0,
    };
    for (const e of effs.values()) c[e.status]++;
    return c;
  }, [effs]);
  const visible = filter === 'all' ? items : items.filter((it) => effs.get(it.id)?.status === filter);

  // What adopting would do.
  const chosen = items.filter((it) => checked[it.id] && adoptable(effs.get(it.id) as Effective));
  const replacing = chosen.filter((it) => !choices[it.id] && (it.status === 'already_here' || it.existing)).length;
  const newTitles = new Set(
    chosen
      .map((it) => effs.get(it.id)?.cand)
      .filter((c) => c && !c.in_library)
      .map((c) => `${c?.kind}-${c?.tmdb_id}`),
  ).size;
  const leftHere = items.filter((it) => !checked[it.id] && effs.get(it.id)?.status === 'already_here').length;
  const explain = [
    mode === 'link'
      ? 'Hard links where the folder is on the same disk, copies where not. The originals stay where they are.'
      : 'Each file is moved into the library. On another disk it is copied, the copy is checked, and only then is the original deleted.',
    newTitles ? `${plural(newTitles, 'title is', 'titles are')} new to the library and added without following, so nothing downloads.` : '',
    replacing ? `${plural(replacing, 'file replaces', 'files replace')} one already in the library; the old one is kept aside in .reel-replaced.` : '',
    leftHere ? `${plural(leftHere, 'file is', 'files are')} already here and left out.` : '',
  ]
    .filter(Boolean)
    .join(' ');

  const runAdopt = async () => {
    const body: AdoptRequestItem[] = chosen.map((it) => {
      const e = effs.get(it.id) as Effective;
      const c = e.cand;
      const req: AdoptRequestItem = {
        path: it.path,
        replace: !choices[it.id] && (it.status === 'already_here' || !!it.existing),
      };
      if (c?.title_id) req.title_id = c.title_id;
      else if (c) {
        req.kind = c.kind;
        req.tmdb_id = c.tmdb_id;
      }
      if (e.kind === 'series') {
        req.season = e.season;
        req.episode = e.episode;
      }
      return req;
    });
    setBusy(true);
    setError('');
    try {
      const j = await reel.importFilesAdopt(body, mode);
      last.set('adopt', j.id);
      setAdopt(j);
      setOpen(null);
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const posters = useMemo(() => {
    const byPath = new Map<string, string>();
    for (const it of items) byPath.set(it.path, effs.get(it.id)?.cand?.poster ?? '');
    const out = new Map<string, string>();
    for (const r of adopt?.results ?? []) if (r.title_id && !out.get(r.title_id)) out.set(r.title_id, byPath.get(r.path) ?? '');
    return out;
  }, [items, effs, adopt]);

  const allVisibleOn = visible.length > 0 && visible.every((it) => !adoptable(effs.get(it.id) as Effective) || checked[it.id]);
  const anyAdoptable = visible.some((it) => adoptable(effs.get(it.id) as Effective));

  return (
    <div className="reel-if">
      <Note>An old download folder, or a disk from another computer: Reel matches each file against the library and TMDB. Nothing changes until you adopt.</Note>

      <div className="reel-if-folder">
        <label className="reel-if-path">
          <LineIcon name="folder" size={17} inherit />
          <input
            value={path}
            placeholder="/media/downloads/from-old-pc"
            aria-label="Folder to import from"
            spellCheck={false}
            autoComplete="off"
            onChange={(e) => setPath(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && path.trim()) void look();
            }}
          />
        </label>
        <Btn onClick={() => setFolderOpen(true)}>Choose folder…</Btn>
        <Btn variant={scan ? 'default' : 'primary'} icon="refresh" busy={busy || !!scan?.running} disabled={!path.trim()} onClick={() => void look()}>
          {scan ? 'Look again' : 'Look'}
        </Btn>
      </div>
      <FormError>{error}</FormError>

      {scan?.running ? (
        <div className="reel-if-progress" role="status" aria-live="polite">
          <span>{scan.total ? `Reading ${scan.done.toLocaleString()} of ${plural(scan.total, 'file', 'files')}…` : 'Looking for video files…'}</span>
          <div className="reel-st-meter" aria-hidden="true">
            <i
              style={{
                width: `${scan.total ? Math.round((scan.done / scan.total) * 100) : 4}%`,
              }}
            />
          </div>
        </div>
      ) : null}

      {!scan ? (
        <Empty picture="library" title="Bring in files from another folder">
          Type the folder's path or choose it, then Look. Reel lists every film and episode it finds there and what it thinks each one is.
        </Empty>
      ) : null}

      {scan && !scan.running && scan.error ? <Note role="alert">{`Reel stopped reading the folder: ${scan.error}`}</Note> : null}

      {scan && !scan.running && !scan.error && items.length === 0 ? (
        <Empty picture="nothing-found" title="No video files here">
          Reel found no films or episodes in {scan.path} or the folders inside it. Samples, extras and hidden folders are skipped.
        </Empty>
      ) : null}

      {adopt ? (
        <>
          {adopt.running ? (
            <div className="reel-if-progress" role="status" aria-live="polite">
              <span>{`${adopt.mode === 'move' ? 'Moving' : 'Adopting'} ${adopt.done.toLocaleString()} of ${plural(adopt.total, 'file', 'files')}…`}</span>
              <div className="reel-st-meter" aria-hidden="true">
                <i
                  style={{
                    width: `${adopt.total ? Math.round((adopt.done / adopt.total) * 100) : 4}%`,
                  }}
                />
              </div>
            </div>
          ) : (
            <Note>
              {[
                adopt.counts.imported ? `${plural(adopt.counts.imported, 'file', 'files')} adopted.` : 'No file was adopted.',
                adopt.counts.skipped ? `${plural(adopt.counts.skipped, 'file was', 'files were')} left out.` : '',
                adopt.counts.failed ? `${plural(adopt.counts.failed, 'file', 'files')} could not be adopted; the reasons are below.` : '',
                'Look again to see the folder as it is now.',
              ]
                .filter(Boolean)
                .join(' ')}
            </Note>
          )}
          {adopt.results.length ? <Results results={adopt.results} posters={posters} /> : null}
        </>
      ) : null}

      {!adopt && items.length > 0 ? (
        <>
          <div className="reel-if-filters">
            <div className="reel-if-segs">
              <Segmented<Filter>
                label="Show"
                options={[
                  { id: 'all', label: `All ${items.length}` },
                  ...FILTERS.map((f) => ({
                    id: f,
                    label: `${STATUS_WORD[f]} ${counts[f]}`,
                  })),
                ]}
                value={filter}
                onChange={(f) => {
                  setFilter(f);
                  setShown(PAGE);
                }}
                className="reel-st-seg"
              />
            </div>
            <span className="grow" />
            <span className="reel-if-read">{readLine(scan as HandJob)}</span>
          </div>
          {scan?.truncated ? (
            <Note role="alert">The folder holds more video files than Reel reads at once. Adopt these, then look again for the rest.</Note>
          ) : null}

          <div className="reel-if-table">
            <div className="reel-if-row reel-if-head">
              <span className="reel-if-check">
                <input
                  type="checkbox"
                  checked={allVisibleOn && anyAdoptable}
                  disabled={!anyAdoptable}
                  aria-label="Tick every file shown"
                  onChange={(e) => {
                    const on = e.target.checked;
                    setChecked((c) => {
                      const next = { ...c };
                      for (const it of visible) if (adoptable(effs.get(it.id) as Effective)) next[it.id] = on;
                      return next;
                    });
                  }}
                />
              </span>
              <span className="reel-if-file">File</span>
              <span className="reel-if-match">Reel thinks it is</span>
              <span className="reel-if-conf" />
              <span className="reel-if-quality">Quality</span>
              <span className="reel-if-size">Size</span>
              <span />
            </div>
            <div role="list" aria-label="Files found">
              {visible.slice(0, shown).map((it) => (
                <FileRow
                  key={it.id}
                  item={it}
                  eff={effs.get(it.id) as Effective}
                  checked={!!checked[it.id]}
                  open={open === it.id}
                  onCheck={(on) => setChecked((c) => ({ ...c, [it.id]: on }))}
                  onToggle={() => setOpen((o) => (o === it.id ? null : it.id))}
                  onChoose={(c) => {
                    setChoices((m) => ({ ...m, [it.id]: c }));
                    setChecked((m) => ({ ...m, [it.id]: true }));
                    setOpen(null);
                  }}
                />
              ))}
            </div>
            {visible.length === 0 ? <p className="reel-st-empty m-0 px-4">No files under this filter.</p> : null}
            {visible.length > shown ? (
              <div className="reel-if-more">
                <Btn variant="quiet" onClick={() => setShown((n) => n + PAGE)}>
                  {`Show ${Math.min(PAGE, visible.length - shown)} more of ${visible.length - shown}`}
                </Btn>
              </div>
            ) : null}
          </div>

          <div className="reel-if-adopt">
            <div className="reel-if-adopt-text">
              <b>{chosen.length ? `Adopt ${plural(chosen.length, 'file', 'files')} into the library` : 'Tick the files to adopt'}</b>
              <p>{explain}</p>
            </div>
            <fieldset className="reel-if-modes">
              <legend className="sr-only">How to adopt</legend>
              <label>
                <input type="radio" name="if-mode" checked={mode === 'link'} onChange={() => setMode('link')} />
                Link or copy
              </label>
              <label>
                <input type="radio" name="if-mode" checked={mode === 'move'} onChange={() => setMode('move')} />
                Move
              </label>
            </fieldset>
            <Btn variant="primary" busy={busy} disabled={chosen.length === 0} onClick={() => void runAdopt()}>
              {`${mode === 'move' ? 'Move' : 'Adopt'} ${plural(chosen.length, 'file', 'files')}`}
            </Btn>
          </div>
        </>
      ) : null}

      <FolderDialog
        open={folderOpen}
        start={path}
        onClose={() => setFolderOpen(false)}
        onChoose={(p) => {
          setFolderOpen(false);
          setPath(p);
          void look(p);
        }}
      />
    </div>
  );
}
