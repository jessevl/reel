/**
 * @file PersonScreen.tsx
 * @description A person's page (/person/$id), reached from any cast or crew name: the portrait, what TMDB says they
 * are known for, when and where they were born, the biography (cut to a few lines, More), chips for how much of their
 * work is in the library or on the watchlist; Known for (posters with the usual chips and actions); the filmography by
 * decade, newest first, with a role filter (All, Acting, Directing, Writing, Producing, other crew, In your library),
 * each line saying its state in the library or offering Add (a series opens its page, where the add card asks which
 * episodes); and the people they often work with. On a phone everything stacks.
 * Used by: routes/_app.person.$id.
 */
import { useMemo, useState } from 'react';
import { LineIcon } from '@frameer/icons';
import { useIsMobile } from '@frameer/shell';
import { reel } from '@/api/reel';
import type { PersonCredit, PersonPage } from '@/api/types';
import { Page, Row } from '@/components/ui/Bar';
import { Clamp } from '@/components/ui/Clamp';
import { Empty, Loading } from '@/components/ui/Empty';
import { Picture } from '@/components/ui/Picture';
import { Shelf } from '@/components/ui/Shelf';
import { StateChip } from '@/components/ui/StateChip';
import { addAndFollow } from '@/components/discover/actions';
import { DiscoverPoster } from '@/components/discover/DiscoverPoster';
import { resetPatches, useItemView, useWhere } from '@/components/discover/itemStore';
import { itemKey, kindWord, plural } from '@/components/discover/kit';
import { ChipChoice, ErrorState, type Chip } from '@/components/discover/parts';
import { useLoad } from '@/components/discover/useLoad';
import { PersonLink, TitleLink } from '@/components/title/links';
import { day } from '@/lib/format';
import './person.css';

type Role = 'all' | 'acting' | 'directing' | 'writing' | 'producing' | 'crew' | 'library';

const DEPT: Record<string, Role> = { Acting: 'acting', Directing: 'directing', Writing: 'writing', Production: 'producing' };
const PARENT = { label: 'Discover', href: '/discover' };

function rolesOf(c: PersonCredit): Set<Role> {
  const out = new Set<Role>();
  for (const d of c.departments) out.add(DEPT[d] ?? 'crew');
  return out;
}

/** "Actor and producer", "Director", from TMDB's department and what else the credits hold. */
function knownWord(p: PersonPage): string {
  const words: Record<string, string> = { Acting: 'Actor', Directing: 'Director', Writing: 'Writer', Production: 'Producer', Sound: 'Composer', Camera: 'Cinematographer', Editing: 'Editor' };
  const first = words[p.known_for] ?? p.known_for;
  const produces = p.known_for !== 'Production' && p.credits.filter((c) => c.departments.includes('Production')).length >= 3;
  return produces && first ? `${first} and producer` : first;
}

function initials(name: string): string {
  return name
    .split(' ')
    .map((w) => w[0])
    .join('')
    .slice(0, 2);
}

export function PersonScreen({ id }: { id: string }) {
  const n = Number(id);
  const valid = Number.isInteger(n) && n > 0;
  const page = useLoad(valid ? `person:${n}` : null, async () => {
    const p = await reel.person(n);
    resetPatches();
    return p;
  });
  if (!valid)
    return (
      <Page title="Person" parent={PARENT}>
        <Empty picture="nothing-found" icon="search" title="Not found">
          This address does not point at a person.
        </Empty>
      </Page>
    );
  if (!page.data)
    return (
      <Page title="Person" parent={PARENT}>
        {page.error ? <ErrorState error={page.error} onRetry={page.reload} /> : <Loading />}
      </Page>
    );
  return <Person key={page.data.id} p={page.data} />;
}

function Person({ p }: { p: PersonPage }) {
  const phone = useIsMobile();
  const [role, setRole] = useState<Role>('all');
  useWhere(p.known_for_titles);
  const inLibrary = p.credits.filter((c) => c.library).length;
  const onWatchlist = p.credits.filter((c) => c.watchlist && !c.library).length;

  const chips = useMemo(() => {
    const count = (r: Role) => (r === 'all' ? p.credits.length : r === 'library' ? p.credits.filter((c) => c.library).length : p.credits.filter((c) => rolesOf(c).has(r)).length);
    const all: Chip<Role>[] = [
      { id: 'all', label: 'All', count: count('all') },
      { id: 'acting', label: 'Acting', count: count('acting') },
      { id: 'directing', label: 'Directing', count: count('directing') },
      { id: 'writing', label: 'Writing', count: count('writing') },
      { id: 'producing', label: 'Producing', count: count('producing') },
      { id: 'crew', label: 'Other crew', count: count('crew') },
      { id: 'library', label: 'In your library', count: count('library') },
    ];
    return all.filter((c) => c.id === 'all' || (c.count ?? 0) > 0);
  }, [p.credits]);

  const shown = p.credits.filter((c) => (role === 'all' ? true : role === 'library' ? !!c.library : rolesOf(c).has(role)));
  const decades = new Map<string, PersonCredit[]>();
  for (const c of shown) {
    const key = c.year ? `${Math.floor(c.year / 10) * 10}s` : 'Announced';
    decades.set(key, [...(decades.get(key) ?? []), c]);
  }

  const born = [p.birthday ? `Born ${day(p.birthday)}` : '', p.place_of_birth].filter(Boolean).join(' · ');
  const often = p.often_with.length > 0 && (
    <aside className="pp-often" aria-labelledby="pp-often-h">
      <h2 id="pp-often-h">Often works with</h2>
      <ul>
        {p.often_with.map((o) => (
          <li key={o.id}>
            <PersonLink id={o.id} className="pp-often-row">
              <span className="pp-face">
                <Picture path={o.picture} size="w92" alt="" fallback={initials(o.name)} />
              </span>
              <span className="pp-often-text">
                <span className="pp-often-name">{o.name}</span>
                <span className="pp-often-what">{o.titles.slice(0, 3).join(', ')}</span>
              </span>
            </PersonLink>
          </li>
        ))}
      </ul>
    </aside>
  );

  return (
    <Page title={p.name} count="Person" parent={PARENT} statusRight="Details from TMDB">
      <section className="pp-head">
        <div className="pp-portrait">
          <Picture path={p.picture} size="w342" alt={p.name} fallback={initials(p.name)} />
        </div>
        <div className="pp-about">
          {p.known_for && <div className="pp-known">{knownWord(p)}</div>}
          <h1>{p.name}</h1>
          <div className="pp-facts">
            {born && <span>{born}</span>}
            {p.deathday && <span>Died {day(p.deathday)}</span>}
            <span>{plural(p.credits.length, 'credit')}</span>
          </div>
          {p.biography && <Clamp text={p.biography} lines={phone ? 4 : 5} className="pp-bio" />}
          {(inLibrary > 0 || onWatchlist > 0) && (
            <div className="flex flex-wrap gap-1.5">
              {inLibrary > 0 && <StateChip state="available" label={`${inLibrary} in your library`} />}
              {onWatchlist > 0 && <StateChip state="muted" label={`${onWatchlist} on your watchlist`} />}
            </div>
          )}
        </div>
        {!phone && often}
      </section>
      {p.known_for_titles.length > 0 && (
        <Row title="Known for" note="Most watched on TMDB">
          <Shelf label="Known for">
            {p.known_for_titles.map((it) => (
              <DiscoverPoster key={itemKey(it)} item={it} sub={[it.reason, it.year || ''].filter(Boolean).join(' · ')} />
            ))}
          </Shelf>
        </Row>
      )}
      {phone && often}
      <section aria-labelledby="pp-film-h" className="pp-film-sec">
        <div className="pp-film-head">
          <h2 id="pp-film-h">Filmography</h2>
          <ChipChoice label="Show roles" chips={chips} value={role} onChange={setRole} />
        </div>
        {shown.length === 0 ? (
          <p className="m-0 text-[13.5px] text-[var(--ink-2)]">None of their work is in your library yet.</p>
        ) : (
          <div className="reel-list pp-film">
            {[...decades.entries()].map(([decade, list]) => (
              <div key={decade} role="group" aria-label={decade}>
                <div className="pp-decade">{decade}</div>
                <ul>
                  {list.map((c) => (
                    <CreditLine key={itemKey(c)} c={c} />
                  ))}
                </ul>
              </div>
            ))}
          </div>
        )}
      </section>
    </Page>
  );
}

function CreditLine({ c }: { c: PersonCredit }) {
  const view = useItemView(c);
  const what = [c.roles.slice(0, 2).join(', '), kindWord(c.kind), c.kind === 'series' && c.episodes > 0 ? plural(c.episodes, 'episode') : ''].filter(Boolean).join(' · ');
  let right;
  if (view.library) right = <StateChip state={view.library.state} progress={view.library.progress} />;
  else if (view.watchlist) right = <StateChip state="muted" label="On your watchlist" />;
  else if (c.kind === 'series')
    right = (
      <TitleLink kind={c.kind} tmdbId={c.tmdb_id} className="pp-add" aria-label={`Add ${c.title}: choose which episodes`}>
        <LineIcon name="plus" size={14} inherit />
        Add
      </TitleLink>
    );
  else
    right = (
      <button type="button" className="pp-add" disabled={view.busy} onClick={() => void addAndFollow(c)} aria-label={`Add ${c.title} and follow it`}>
        <LineIcon name="plus" size={14} inherit />
        {view.busy ? 'Adding…' : 'Add'}
      </button>
    );
  return (
    <li className="pp-line">
      <span className="pp-year reel-mono">{c.year || '—'}</span>
      <TitleLink kind={c.kind} tmdbId={c.tmdb_id} className="pp-line-pic" aria-hidden="true" tabIndex={-1}>
        <Picture path={c.poster} size="w92" alt="" fallback="" />
      </TitleLink>
      <span className="pp-line-text">
        <TitleLink kind={c.kind} tmdbId={c.tmdb_id} className="pp-line-title">
          {c.title}
        </TitleLink>
        <span className="pp-line-what">{what}</span>
      </span>
      <span className="pp-line-state">{right}</span>
    </li>
  );
}
