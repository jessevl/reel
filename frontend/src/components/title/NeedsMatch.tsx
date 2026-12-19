/**
 * @file NeedsMatch.tsx
 * @description A folder Reel found on disk but could not be sure about: the folder's name, the scanner's guesses as
 * posters, and a search on TMDB (only titles of the same kind) to pick the right one. Picking one matches the title
 * at once; the page then shows the matched title.
 * Used by: TitleScreen (when title.match is "needs_match").
 */
import { useState, type FormEvent } from 'react';
import { Button } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { Kind } from '@/api/types';
import { Picture } from '@/components/ui/Picture';
import type { TitleActions } from './actions';
import { Shelf } from '@/components/ui/Shelf';

interface Candidate {
  tmdb_id: number;
  title: string;
  year: number;
  poster: string;
}

export function NeedsMatch({ actions }: { actions: TitleActions }) {
  const { page, run, setPage } = actions;
  const t = page.title;
  const [q, setQ] = useState(t.title);
  const [results, setResults] = useState<Candidate[] | null>(null);
  const [searching, setSearching] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<number | null>(null);

  const search = async (e: FormEvent) => {
    e.preventDefault();
    const query = q.trim();
    if (!query) return;
    setSearching(true);
    setError(null);
    try {
      const r = await reel.discoverSearch(query);
      if (r.error) setError(r.error);
      setResults(r.results.filter((i) => i.kind === t.kind));
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setSearching(false);
    }
  };

  const pick = async (c: Candidate) => {
    setBusy(c.tmdb_id);
    const p = await run(() => reel.matchTitle(t.id, c.tmdb_id), `Matched to ${c.title}${c.year ? ` (${c.year})` : ''}.`);
    setBusy(null);
    if (p) setPage(p);
  };

  const guesses = t.match_guesses ?? [];
  return (
    <section className="ti-match" aria-labelledby="ti-match-h">
      <h2 id="ti-match-h">Which {kindWord(t.kind)} is this?</h2>
      <p>
        Reel found this folder but could not be sure which {kindWord(t.kind)} it holds. Pick the right one and it is matched, renamed where needed and
        played like the rest.
      </p>
      {t.folder && <p className="ti-match-folder reel-mono ti-break">{t.folder}</p>}
      {guesses.length > 0 && (
        <>
          <h3>Reel's guesses</h3>
          <Candidates list={guesses} busy={busy} onPick={(c) => void pick(c)} />
        </>
      )}
      <form className="ti-match-search" onSubmit={(e) => void search(e)} role="search">
        <label htmlFor="ti-match-q" className="sr-only">
          Search TMDB
        </label>
        <input id="ti-match-q" className="ti-input" value={q} onChange={(e) => setQ(e.target.value)} placeholder={`Search ${kindWord(t.kind)}s on TMDB`} />
        <Button type="submit" size="sm" variant="secondary" disabled={searching || !q.trim()} icon={<LineIcon name="search" size={15} inherit />}>
          {searching ? 'Searching…' : 'Search'}
        </Button>
      </form>
      {error && <p className="ti-bad">{error}</p>}
      {results && results.length === 0 && !error && <p className="ti-quiet-text">No {kindWord(t.kind)}s found for “{q.trim()}”. Try the original title or fewer words.</p>}
      {results && results.length > 0 && <Candidates list={results} busy={busy} onPick={(c) => void pick(c)} />}
    </section>
  );
}

function kindWord(kind: Kind): string {
  return kind === 'film' ? 'film' : 'series';
}

function Candidates({ list, busy, onPick }: { list: Candidate[]; busy: number | null; onPick: (c: Candidate) => void }) {
  return (
    <Shelf label="Candidates">
      {list.map((c) => (
        <button key={c.tmdb_id} type="button" className="ti-candidate" disabled={busy !== null} onClick={() => onPick(c)} aria-label={`This is ${c.title}${c.year ? ` (${c.year})` : ''}`}>
          <Picture path={c.poster} alt="" fallback={c.title} />
          <span className="ti-candidate-title">{c.title}</span>
          <span className="ti-candidate-sub">{busy === c.tmdb_id ? 'Matching…' : c.year || 'Year unknown'}</span>
        </button>
      ))}
    </Shelf>
  );
}
