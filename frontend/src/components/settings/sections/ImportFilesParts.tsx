/**
 * @file ImportFilesParts.tsx
 * @description The parts of Settings › Import files: one file's row (checkbox, file name, what Reel thinks it is with
 * a small poster, the confidence chip, quality, size, Change), the "Which title is this?" panel a row opens (search
 * box, Series or Film, candidate cards, season and episode read from the name and editable, Use), the folder browser
 * behind "Choose folder…", and the list of what adopting did.
 * Rules: a row is only ticked when Reel knows the title (and, for a series, the episode). Choosing a title in the
 * panel makes the row matched and ticks it; nothing is sent until Adopt. The folder browser lists folders only and
 * cannot choose one inside the library.
 * Used by: ImportFilesSection.
 */
import { useEffect, useId, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';
import { Segmented } from '@frameer/components/ui';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { AdoptResult, HandCandidate, HandDirs, HandItem, HandStatus, Kind } from '@/api/types';
import { bytes, shortCode } from '@/lib/format';
import { Picture } from '@/components/ui/Picture';
import { StateChip } from '@/components/ui/StateChip';
import { Btn, Dialog, FormError } from '../kit';
import { adoptable, STATUS_WORD, type Choice, type Effective } from './importFilesModel';
import './importFiles.css';

const STATUS_CHIP: Record<HandStatus, 'available' | 'wanted' | 'failed' | 'muted'> = {
  matched: 'available',
  unsure: 'wanted',
  not_matched: 'failed',
  already_here: 'muted',
};

function titleLine(c: HandCandidate): string {
  return c.year ? `${c.title} (${c.year})` : c.title;
}

/** "Firefly · S1 E1 · Serenity" or "Sicario (2015)". */
function matchLine(e: Effective): { main: string; sub: string } {
  if (!e.cand) return { main: 'Nothing found', sub: '' };
  if (e.kind === 'film')
    return {
      main: titleLine(e.cand),
      sub: e.cand.in_library ? 'In the library' : 'New to the library',
    };
  const parts = [e.cand.title];
  if (e.season >= 0 && e.episode > 0) parts.push(shortCode(e.season, e.episode));
  if (e.episodeName) parts.push(e.episodeName);
  return {
    main: parts.join(' · '),
    sub: e.cand.in_library ? 'In the library' : 'New to the library',
  };
}

function Poster({ path, alt, size = 'w92' }: { path: string | undefined; alt: string; size?: string }) {
  if (!path) return <span className="reel-if-poster empty" aria-hidden="true" />;
  return (
    <span className="reel-if-poster">
      <Picture path={path} size={size} alt={alt} fallback="" />
    </span>
  );
}

// ── A row ───────────────────────────────────────────────────────────────────

interface RowProps {
  item: HandItem;
  eff: Effective;
  checked: boolean;
  open: boolean;
  onCheck: (on: boolean) => void;
  onToggle: () => void;
  onChoose: (c: Choice) => void;
}

export function FileRow({ item, eff, checked, open, onCheck, onToggle, onChoose }: RowProps) {
  const line = matchLine(eff);
  const quality = item.quality || (item.media?.resolution ? `Unknown-${item.media.resolution}p` : '');
  const panelId = `if-pick-${item.id}`;
  return (
    <div className="reel-if-item" data-open={open || undefined} role="listitem">
      <div className="reel-if-row">
        <span className="reel-if-check">
          <input type="checkbox" checked={checked} disabled={!adoptable(eff)} onChange={(e) => onCheck(e.target.checked)} aria-label={`Adopt ${item.name}`} />
        </span>
        <span className="reel-if-file" title={item.path}>
          <b>{item.name}</b>
          {item.folder ? <small>{item.folder}</small> : null}
        </span>
        <span className="reel-if-match">
          <Poster path={eff.cand?.poster} alt="" />
          <span className="reel-if-match-text">
            <b className={eff.cand ? undefined : 'none'}>{line.main}</b>
            {line.sub ? <small>{line.sub}</small> : null}
          </span>
        </span>
        <span className="reel-if-conf" title={item.why}>
          <StateChip state={STATUS_CHIP[eff.status]} label={STATUS_WORD[eff.status]} />
        </span>
        <span className={quality ? 'reel-if-quality' : 'reel-if-quality none'}>{quality || 'Unknown'}</span>
        <span className="reel-if-size">{bytes(item.size)}</span>
        <button type="button" className="reel-if-change" aria-expanded={open} aria-controls={panelId} onClick={onToggle}>
          {open ? 'Close' : 'Change'}
        </button>
      </div>
      {open ? <TitlePicker id={panelId} item={item} eff={eff} onChoose={onChoose} /> : null}
    </div>
  );
}

// ── "Which title is this?" ──────────────────────────────────────────────────

function TitlePicker({ id, item, eff, onChoose }: { id: string; item: HandItem; eff: Effective; onChoose: (c: Choice) => void }) {
  const [kind, setKind] = useState<Kind>(eff.kind);
  const [query, setQuery] = useState(item.parsed.title || item.match?.title || '');
  const initial = [item.match, ...item.candidates].filter((c): c is HandCandidate => !!c);
  const [found, setFound] = useState<HandCandidate[] | null>(null);
  const [error, setError] = useState('');
  const [picked, setPicked] = useState<HandCandidate | null>(eff.cand);
  const fromName = item.parsed.season >= 0 && item.parsed.episodes.length > 0;
  const [season, setSeason] = useState(String(eff.season >= 0 ? eff.season : item.parsed.season >= 0 ? item.parsed.season : 1));
  const [episode, setEpisode] = useState(String(eff.episode > 0 ? eff.episode : (item.parsed.episodes[0] ?? '')));
  const seasonId = useId();
  const episodeId = useId();

  // Searching: the typed words, for the chosen kind; the first view shows Reel's own guesses.
  const touched = found !== null || kind !== eff.kind || query !== (item.parsed.title || item.match?.title || '');
  useEffect(() => {
    if (!touched || !query.trim()) return;
    const ctl = new AbortController();
    const t = window.setTimeout(() => {
      reel.importFilesSearch(kind, query, ctl.signal).then(
        (r) => {
          setFound(r.candidates);
          setError('');
        },
        (err: unknown) => {
          if (!ctl.signal.aborted) setError(messageOf(err));
        },
      );
    }, 300);
    return () => {
      ctl.abort();
      window.clearTimeout(t);
    };
  }, [kind, query, touched]);

  const list = (found ?? initial.filter((c) => c.kind === kind)).slice(0, 8);
  const s = Number(season);
  const ep = Number(episode);
  const needsEpisode = picked?.kind === 'series';
  const ready = !!picked && (!needsEpisode || (Number.isInteger(s) && s >= 0 && Number.isInteger(ep) && ep > 0 && season !== '' && episode !== ''));

  return (
    <div className="reel-if-pick" id={id} role="group" aria-label={`Which title is ${item.name}?`}>
      <h3>Which title is this?</h3>
      {item.why ? <p className="reel-if-pick-why">{item.why}</p> : null}
      <div className="reel-if-pick-search">
        <label className="reel-if-search">
          <LineIcon name="search" size={15} inherit />
          <input type="search" value={query} placeholder="Search for the title" aria-label="Search for the title" onChange={(e) => setQuery(e.target.value)} />
        </label>
        <Segmented<Kind>
          label="Kind"
          options={[
            { id: 'series', label: 'Series' },
            { id: 'film', label: 'Film' },
          ]}
          value={kind}
          onChange={(k) => {
            setKind(k);
            setPicked(null);
          }}
          className="reel-st-seg"
        />
      </div>
      {list.length ? (
        <div className="reel-if-cands" role="group" aria-label="Titles">
          {list.map((c) => (
            <button
              key={`${c.kind}-${c.tmdb_id}`}
              type="button"
              className="reel-if-cand"
              aria-pressed={picked?.tmdb_id === c.tmdb_id && picked.kind === c.kind}
              onClick={() => setPicked(c)}
            >
              <Poster path={c.poster} alt="" />
              <span className="reel-if-cand-text">
                <b>{c.title}</b>
                <small>{[c.year || null, c.in_library ? 'In the library' : 'From TMDB'].filter(Boolean).join(' · ')}</small>
              </span>
            </button>
          ))}
        </div>
      ) : (
        <p className="reel-if-pick-empty">
          {query.trim() ? 'Nothing found by that name. Try fewer words, or the other kind.' : 'Type the title to search for it.'}
        </p>
      )}
      <FormError>{error}</FormError>
      <div className="reel-if-pick-foot">
        {needsEpisode ? (
          <div className="reel-if-ep">
            <label htmlFor={seasonId}>
              Season
              <input
                id={seasonId}
                className="reel-st-input num"
                type="number"
                inputMode="numeric"
                min={0}
                value={season}
                onChange={(e) => setSeason(e.target.value)}
              />
            </label>
            <label htmlFor={episodeId}>
              Episode
              <input
                id={episodeId}
                className="reel-st-input num"
                type="number"
                inputMode="numeric"
                min={1}
                value={episode}
                onChange={(e) => setEpisode(e.target.value)}
              />
            </label>
            <span className="reel-if-ep-note">{fromName ? 'Read from the name' : 'The name does not say; fill them in'}</span>
          </div>
        ) : null}
        <Btn
          variant="primary"
          disabled={!ready}
          onClick={() =>
            picked &&
            onChoose({
              cand: picked,
              season: needsEpisode ? s : -1,
              episode: needsEpisode ? ep : -1,
            })
          }
        >
          {picked ? `Use ${picked.title}` : 'Choose a title'}
        </Btn>
      </div>
    </div>
  );
}

// ── The folder browser ──────────────────────────────────────────────────────

export function FolderDialog({ open, start, onClose, onChoose }: { open: boolean; start: string; onClose: () => void; onChoose: (path: string) => void }) {
  const [dirs, setDirs] = useState<HandDirs | null>(null);
  const [error, setError] = useState('');
  const [at, setAt] = useState<string | undefined>(undefined);

  useEffect(() => {
    if (!open) return;
    let live = true;
    reel.importFilesDirs(at).then(
      (d) => {
        if (!live) return;
        setDirs(d);
        setError('');
      },
      (err: unknown) => live && setError(messageOf(err)),
    );
    return () => {
      live = false;
    };
  }, [open, at]);

  // Each opening starts where the field points, or at the first starting place.
  const [wasOpen, setWasOpen] = useState(open);
  if (wasOpen !== open) {
    setWasOpen(open);
    if (open) {
      setAt(start.trim() || undefined);
      setDirs(null);
      setError('');
    }
  }

  return (
    <Dialog
      open={open}
      title="Choose a folder"
      onClose={onClose}
      size="lg"
      footer={
        <>
          <Btn onClick={onClose}>Cancel</Btn>
          <Btn variant="primary" disabled={!dirs || dirs.library} onClick={() => dirs && onChoose(dirs.path)}>
            Choose this folder
          </Btn>
        </>
      }
    >
      {dirs?.places.length ? (
        <div className="reel-if-places" role="group" aria-label="Places">
          {dirs.places.map((p) => (
            <button key={p.path} type="button" className="reel-st-toggle" title={p.path} aria-pressed={dirs.path === p.path} onClick={() => setAt(p.path)}>
              <LineIcon name={p.label === 'Downloads' ? 'download' : 'folder'} size={14} inherit />
              <span>{p.label}</span>
            </button>
          ))}
        </div>
      ) : null}
      {dirs ? (
        <>
          <div className="reel-if-here">
            <button type="button" className="reel-st-icon" aria-label="Up one folder" disabled={!dirs.parent} onClick={() => setAt(dirs.parent)}>
              <LineIcon name="folderup" size={16} inherit />
            </button>
            <span title={dirs.path}>{dirs.path}</span>
          </div>
          {dirs.library ? (
            <p className="reel-st-hint m-0">This folder is part of the library. Files there are found by Scan now in Settings › Library.</p>
          ) : null}
          <div className="reel-if-dirs" role="group" aria-label="Folders">
            {dirs.dirs.length ? (
              dirs.dirs.map((d) => (
                <button key={d.path} type="button" className="reel-if-dir" onClick={() => setAt(d.path)}>
                  <LineIcon name="folder" size={16} inherit />
                  <span>{d.name}</span>
                  {d.library ? <span className="reel-st-badge">Library</span> : null}
                  <LineIcon name="chevronright" size={14} inherit />
                </button>
              ))
            ) : (
              <p className="reel-if-dirs-empty">No folders inside this one.</p>
            )}
          </div>
        </>
      ) : error ? null : (
        <p className="reel-st-hint m-0">Reading…</p>
      )}
      <FormError>{error}</FormError>
    </Dialog>
  );
}

// ── What adopting did ───────────────────────────────────────────────────────

const RESULT_CHIP: Record<AdoptResult['status'], { state: 'available' | 'muted' | 'failed'; word: string }> = {
  imported: { state: 'available', word: 'Adopted' },
  skipped: { state: 'muted', word: 'Left out' },
  failed: { state: 'failed', word: 'Not adopted' },
};

export function Results({ results, posters }: { results: AdoptResult[]; posters: Map<string, string> }) {
  const titles = new Map<string, string>();
  for (const r of results) if (r.status === 'imported' && r.title_id) titles.set(r.title_id, r.title);
  return (
    <>
      {titles.size ? (
        <div className="reel-if-titles" aria-label="Adopted titles">
          {[...titles].map(([id, title]) => (
            <Link key={id} to="/title/$id" params={{ id }} className="reel-if-title-link">
              <Poster path={posters.get(id)} alt="" />
              {title}
            </Link>
          ))}
        </div>
      ) : null}
      <div className="reel-if-results" role="list" aria-label="What happened to each file">
        {results.map((r) => (
          <div key={r.path} className="reel-if-result" role="listitem">
            <StateChip state={RESULT_CHIP[r.status].state} label={RESULT_CHIP[r.status].word} />
            <b title={r.path}>{r.path.split('/').pop()}</b>
            <p>{r.message}</p>
          </div>
        ))}
      </div>
    </>
  );
}
