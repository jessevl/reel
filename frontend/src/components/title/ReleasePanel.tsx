/**
 * @file ReleasePanel.tsx
 * @description "Choose release": every release the indexers have for an episode, a season or a film, with the
 * decision Reel made about each and why. Accepted ones can be grabbed by hand; the best one carries the coral inset
 * bar (the current item); rejected ones are dimmed with their reason in the bad colour; held ones (no size or posting
 * date yet, so Reel waits for the next indexer check) say so in amber with a Held chip and only a "Grab anyway" link;
 * indexer problems are a note.
 * On the desktop a side panel docked to the right of the title page (over it when the window is narrow); on a phone a
 * bottom sheet. The search runs live on the indexers, so it can take a few seconds and says so.
 * Used by: TitleScreen.
 */
import { useEffect, useRef, useState, type ReactNode } from 'react';
import clsx from 'clsx';
import { useNavigate } from '@tanstack/react-router';
import { Button, MobileSheet, Spinner } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { useIsMobile } from '@frameer/shell';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { Release } from '@/api/types';
import { StateChip } from '@/components/ui/StateChip';
import { bytes } from '@/lib/format';
import { toast } from '@/stores/toast';
import { age } from './words';

export interface ReleaseTarget {
  /** "S4 E5", "Season 2", the film's name. */
  label: string;
  episodeIds?: string[];
  season?: number;
}

interface ReleasePanelProps {
  titleId: string;
  target: ReleaseTarget | null;
  /** The title's quality profile, said in the heading so the reasons make sense. */
  profile: string;
  onClose: () => void;
  /** A grab went to SABnzbd: the page reloads to show it. */
  onGrabbed: () => void;
}

function releaseKey(t: ReleaseTarget): string {
  return `${t.season ?? ''}:${(t.episodeIds ?? []).join(',')}:${t.label}`;
}

export function ReleasePanel({ titleId, target, profile, onClose, onGrabbed }: ReleasePanelProps) {
  const phone = useIsMobile();
  const heading = target ? `Releases for ${target.label}` : 'Releases';
  if (phone) {
    return (
      <MobileSheet isOpen={target !== null} onClose={onClose} title={heading} maxHeight="88dvh">
        {target && <ReleaseBody key={releaseKey(target)} titleId={titleId} target={target} profile={profile} onGrabbed={onGrabbed} sheet />}
      </MobileSheet>
    );
  }
  if (!target) return null;
  return (
    <ReleaseAside heading={heading} onClose={onClose}>
      <ReleaseBody key={releaseKey(target)} titleId={titleId} target={target} profile={profile} onGrabbed={onGrabbed} />
    </ReleaseAside>
  );
}

function ReleaseAside({ heading, onClose, children }: { heading: string; onClose: () => void; children: ReactNode }) {
  const title = useRef<HTMLHeadingElement>(null);
  // The panel takes the focus when it opens, so the keyboard starts in it and Escape closes it.
  useEffect(() => {
    title.current?.focus();
  }, [heading]);
  return (
    <aside
      className="ti-rel"
      aria-label={heading}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && !e.defaultPrevented) {
          e.stopPropagation();
          onClose();
        }
      }}
    >
      <div className="ti-rel-head">
        <h2 ref={title} tabIndex={-1}>
          {heading}
        </h2>
        <button type="button" className="ti-round" aria-label="Close releases" onClick={onClose}>
          <LineIcon name="close" size={16} inherit />
        </button>
      </div>
      {children}
    </aside>
  );
}

type Grab = 'busy' | 'done';

/** Accepted first, best score first; then the held ones, then the rejected, both in the server's order. */
function ordered(list: Release[]): Release[] {
  const ok = list.filter((r) => r.accepted).sort((a, b) => b.score - a.score);
  return [...ok, ...list.filter((r) => !r.accepted && r.held), ...list.filter((r) => !r.accepted && !r.held)];
}

interface BodyProps {
  titleId: string;
  target: ReleaseTarget;
  profile: string;
  onGrabbed: () => void;
  /** In the phone's sheet: the body sets its own height, so the list scrolls and the buttons stay in view. */
  sheet?: boolean;
}

function ReleaseBody({ titleId, target, profile, onGrabbed, sheet = false }: BodyProps) {
  const navigate = useNavigate();
  const [result, setResult] = useState<{ releases: Release[]; problems: string[] } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [grabs, setGrabs] = useState<Record<string, Grab>>({});

  // Bumped by Search again: the effect runs the search anew.
  const [round, setRound] = useState(0);

  useEffect(() => {
    let alive = true;
    reel.releases(titleId, { episodeIds: target.episodeIds, season: target.season }).then(
      (r) => {
        if (!alive) return;
        setResult({ releases: ordered(r.releases), problems: r.problems });
        setLoading(false);
      },
      (err: unknown) => {
        if (!alive) return;
        setError(messageOf(err));
        setLoading(false);
      },
    );
    return () => {
      alive = false;
    };
  }, [titleId, target.episodeIds, target.season, round]);

  const again = () => {
    setLoading(true);
    setResult(null);
    setError(null);
    setGrabs({});
    setRound((n) => n + 1);
  };

  const grab = async (r: Release) => {
    setGrabs((g) => ({ ...g, [r.key]: 'busy' }));
    try {
      await reel.grab(r.key);
      setGrabs((g) => ({ ...g, [r.key]: 'done' }));
      toast(`Sent to SABnzbd: ${target.label}.`, { label: 'Activity', run: () => void navigate({ to: '/activity' }) });
      onGrabbed();
    } catch (err) {
      setGrabs((g) => {
        const next = { ...g };
        delete next[r.key];
        return next;
      });
      toast.error(messageOf(err));
    }
  };

  const releases = result?.releases ?? [];
  const best = releases.find((r) => r.accepted) ?? null;
  const accepted = releases.filter((r) => r.accepted).length;
  const held = releases.filter((r) => r.held).length;

  return (
    <div className={clsx('ti-rel-body', sheet && 'in-sheet')}>
      <p className="ti-rel-sub">
        {loading
          ? 'Asking the indexers. This can take a few seconds.'
          : result
            ? `${releases.length === 1 ? '1 found' : `${releases.length} found`} · ${accepted} accepted${held ? ` · ${held} held` : ''}${profile ? ` · ${profile}` : ''}`
            : ''}
      </p>
      <div className="ti-rel-scroll">
        {loading && (
          <div className="ti-rel-wait">
            <Spinner size={22} label="Searching the indexers" />
          </div>
        )}
        {error && (
          <div className="ti-rel-note bad" role="alert">
            {error}
          </div>
        )}
        {result && result.problems.length > 0 && (
          <div className="ti-rel-note">
            <b>Not every indexer answered.</b>
            <ul>
              {result.problems.map((p) => (
                <li key={p}>{p}</li>
              ))}
            </ul>
          </div>
        )}
        {result && releases.length === 0 && <p className="ti-rel-none">No releases found. Reel keeps looking on its own as new ones appear.</p>}
        {releases.length > 0 && (
          <ul className="ti-rel-list">
            {releases.map((r) => {
              const isBest = r === best;
              const state = grabs[r.key];
              return (
                <li key={r.key} className={clsx('ti-rel-row', isBest && 'best', r.held && 'held', !r.accepted && !r.held && 'no')}>
                  <div className="ti-rel-name">{r.name}</div>
                  <div className="ti-rel-meta">
                    <span className="reel-chip plain" data-state={isBest ? 'available' : 'muted'}>
                      {r.quality || 'Unknown quality'}
                    </span>
                    <span>{r.size > 0 ? bytes(r.size) : 'size unknown'}</span>
                    {age(r.age_hours) && <span>· {age(r.age_hours)}</span>}
                    <span>· {r.indexer}</span>
                    {r.languages.length > 0 && <span>· {r.languages.join(', ').toUpperCase()}</span>}
                    {r.accepted && <span className="ti-score">{r.score > 0 ? `+${r.score}` : r.score}</span>}
                  </div>
                  {r.held ? (
                    <div className="ti-rel-held">
                      <p className="ti-rel-why warn">{r.reason}</p>
                      <StateChip state="wanted" label="Held" />
                    </div>
                  ) : (
                    r.reason && <p className={clsx('ti-rel-why', isBest && 'ok', !r.accepted && 'bad')}>{r.reason}</p>
                  )}
                  {(r.accepted || r.held || r.info_url) && (
                    <div className="ti-rel-acts">
                      {r.accepted && (
                        <Button size="sm" variant={isBest ? 'primary' : 'secondary'} disabled={state !== undefined} onClick={() => void grab(r)}>
                          {state === 'done' ? 'Grabbed' : state === 'busy' ? 'Grabbing…' : 'Grab'}
                        </Button>
                      )}
                      {r.held && (
                        <button type="button" className="ti-link ti-link-btn" disabled={state !== undefined} onClick={() => void grab(r)}>
                          {state === 'done' ? 'Grabbed' : state === 'busy' ? 'Grabbing…' : 'Grab anyway'}
                        </button>
                      )}
                      {r.info_url && (
                        <a className="ti-link" href={r.info_url} target="_blank" rel="noreferrer noopener">
                          Details on {r.indexer}
                        </a>
                      )}
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </div>
      <div className="ti-rel-foot">
        {best && (
          <Button size="sm" variant="primary" disabled={grabs[best.key] !== undefined} onClick={() => void grab(best)}>
            Grab best
          </Button>
        )}
        <Button size="sm" variant="secondary" disabled={loading} onClick={again}>
          Search again
        </Button>
      </div>
    </div>
  );
}
