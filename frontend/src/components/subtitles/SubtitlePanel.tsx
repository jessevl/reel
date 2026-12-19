/**
 * @file SubtitlePanel.tsx
 * @description The subtitle chooser: every subtitle the sites offer for one file in one language, each with its
 * score out of 100 (a bar, green at or above the pass mark), the site, the release it was made for, the reason in one
 * sentence and its tags (hearing impaired, machine translated, forced). Use saves it beside the file at once,
 * whatever its score (the pass mark only guards what Reel does by itself); Preview plays the file with it first.
 * Like the release panel: docked on the right of the page on the desktop (over it when narrow), a sheet on a phone.
 * The search runs live on the sites, so it can take a few seconds and says so.
 * Used by: TitleScreen (Fix subtitles…, ?subtitles=<fileId>&lang=), SubtitlesView (Activity › Subtitles, Choose…).
 */
import { useEffect, useRef, useState, type ReactNode } from 'react';
import clsx from 'clsx';
import { Link } from '@tanstack/react-router';
import { Button, MobileSheet, Spinner } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { useIsMobile } from '@frameer/shell';
import { reelSubtitles } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { SubtitleCandidate, SubtitleCandidates } from '@/api/types';
import { languageName } from '@/components/settings/languages';
import { useSystemSettings } from '@/components/settings/store';
import { toast } from '@/stores/toast';
import { scoreTone } from './words';
import './subtitles.css';

export interface SubtitleTarget {
  fileId: string;
  lang: string;
  /** "Severance S2 E7"; the server's label replaces it once the list is in. */
  label?: string;
  /** The household's languages, to switch between them in the panel. */
  langs?: string[];
}

interface SubtitlePanelProps {
  target: SubtitleTarget | null;
  onClose: () => void;
  /** A subtitle was put in place: the page reloads what it shows. */
  onUsed?: () => void;
  /** Change the language (the page keeps it in its URL). */
  onLang?: (lang: string) => void;
}

export function SubtitlePanel({ target: given, onClose, onUsed, onLang }: SubtitlePanelProps) {
  const phone = useIsMobile();
  const [label, setLabel] = useState('');
  // Without languages from the caller, the household's own (Settings › Subtitles) are offered, the first by default.
  const { read } = useSystemSettings();
  const household = read.strings('subtitles.languages', ['en']);
  const target = given ? { ...given, langs: given.langs ?? household, lang: given.lang || household[0] || 'en' } : null;
  const heading = target ? `${languageName(target.lang)} subtitles${label || target.label ? ` · ${label || target.label}` : ''}` : 'Subtitles';
  const key = target ? `${target.fileId}:${target.lang}` : '';
  const body = target && <ChooserBody key={key} target={target} onUsed={onUsed} onLang={onLang} onLabel={setLabel} sheet={phone} />;
  if (phone) {
    return (
      <MobileSheet isOpen={target !== null} onClose={onClose} title={heading} maxHeight="88dvh">
        {body}
      </MobileSheet>
    );
  }
  if (!target) return null;
  return (
    <Aside heading={heading} onClose={onClose}>
      {body}
    </Aside>
  );
}

function Aside({ heading, onClose, children }: { heading: string; onClose: () => void; children: ReactNode }) {
  const title = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    title.current?.focus();
  }, [heading]);
  return (
    <aside
      className="sb-panel"
      aria-label={heading}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && !e.defaultPrevented) {
          e.stopPropagation();
          onClose();
        }
      }}
    >
      <div className="sb-panel-head">
        <h2 ref={title} tabIndex={-1}>
          {heading}
        </h2>
        <button type="button" className="sb-round" aria-label="Close subtitles" onClick={onClose}>
          <LineIcon name="close" size={16} inherit />
        </button>
      </div>
      {children}
    </aside>
  );
}

interface BodyProps {
  target: SubtitleTarget;
  onUsed?: () => void;
  onLang?: (lang: string) => void;
  onLabel: (label: string) => void;
  sheet: boolean;
}

function ChooserBody({ target, onUsed, onLang, onLabel, sheet }: BodyProps) {
  const [data, setData] = useState<SubtitleCandidates | null>(null);
  const [error, setError] = useState('');
  const [round, setRound] = useState(0);
  const [busy, setBusy] = useState<string | null>(null);
  const [used, setUsed] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    reelSubtitles.candidates(target.fileId, target.lang).then(
      (r) => {
        if (!alive) return;
        setData(r);
        onLabel(r.label);
      },
      (err: unknown) => alive && setError(messageOf(err)),
    );
    return () => {
      alive = false;
    };
  }, [target.fileId, target.lang, round, onLabel]);

  const again = () => {
    setData(null);
    setError('');
    setUsed(null);
    setRound((n) => n + 1);
  };

  const use = async (c: SubtitleCandidate) => {
    setBusy(c.site + c.id);
    try {
      await reelSubtitles.use(target.fileId, { site: c.site, id: c.id, lang: c.lang });
      setUsed(c.site + c.id);
      toast(`${languageName(c.lang)} subtitles from ${c.site_name} are in place.`);
      onUsed?.();
    } catch (err) {
      toast.error(messageOf(err));
    } finally {
      setBusy(null);
    }
  };

  const list = data?.candidates ?? [];
  const best = list.find((c) => !c.refused) ?? null;
  const sites = data ? `${data.sites === 1 ? '1 site' : `${data.sites} sites`}` : '';
  const kind = data?.kind === 'episode' ? 'an episode' : 'a film';
  const current = data?.current;

  return (
    <div className={clsx('sb-panel-body', sheet && 'in-sheet')}>
      <div className="sb-panel-sub">
        <p>
          {data
            ? `${data.sites === 0 ? 'No site answered' : `${list.length === 1 ? '1 found' : `${list.length} found`} on ${sites}`} · pass mark for ${kind}: ${data.pass_mark}`
            : error
              ? ''
              : 'Asking the subtitle sites. This can take a few seconds.'}
        </p>
        {target.langs && target.langs.length > 1 && onLang && (
          <select className="sb-lang" aria-label="Language" value={target.lang} onChange={(e) => onLang(e.target.value)}>
            {target.langs.map((l) => (
              <option key={l} value={l}>
                {languageName(l)}
              </option>
            ))}
          </select>
        )}
      </div>
      <div className="sb-panel-scroll">
        {!data && !error && (
          <div className="sb-wait">
            <Spinner size={22} label="Searching the subtitle sites" />
          </div>
        )}
        {error && (
          <div className="sb-note bad" role="alert">
            {error}
          </div>
        )}
        {current && current.state === 'ok' && current.have !== '' && (
          <p className="sb-current">
            Now: {current.have === 'embedded' ? 'in the file' : current.have === 'disk' ? 'a subtitle beside the file' : current.reason || 'a subtitle Reel took'}
          </p>
        )}
        {data && data.problems.length > 0 && (
          <div className="sb-note">
            <b>Not every site answered.</b>
            <ul>
              {data.problems.map((p) => (
                <li key={p.site}>{p.message}</li>
              ))}
            </ul>
          </div>
        )}
        {data && list.length === 0 && (
          <p className="sb-none">No {languageName(target.lang)} subtitles on any site yet. Reel keeps looking on its own.</p>
        )}
        {list.length > 0 && (
          <ul className="sb-cands">
            {list.map((c) => {
              const id = c.site + c.id;
              const isBest = c === best && c.pass;
              const tone = c.refused ? 'warn' : scoreTone(c.score, data?.pass_mark ?? 70);
              return (
                <li key={id} className={clsx('sb-cand', isBest && 'best', c.refused && 'no')}>
                  <div className={clsx('sb-score', tone)} aria-label={`Score ${c.score} out of 100`}>
                    <b>{c.score}</b>
                    <span className="sb-bar" aria-hidden="true">
                      <i style={{ width: `${c.score}%` }} />
                    </span>
                  </div>
                  <div className="sb-cand-text">
                    <div className="sb-cand-top">
                      <span className="sb-site">{c.site_name}</span>
                      {c.tags.map((t) => (
                        <span key={t} className="reel-chip" data-state={t === 'Machine translated' || t === 'Forced' ? 'wanted' : 'muted'}>
                          {t}
                        </span>
                      ))}
                    </div>
                    {c.release && <div className="sb-release">{c.release}</div>}
                    <p className={clsx('sb-why', tone === 'warn' && 'warn')}>{c.reason}</p>
                    <div className="sb-acts">
                      <Button size="sm" variant={isBest ? 'primary' : 'secondary'} disabled={busy !== null || used === id} onClick={() => void use(c)}>
                        {used === id ? 'In use' : busy === id ? 'Fetching…' : isBest ? 'Use this one' : 'Use'}
                      </Button>
                      <Link
                        to="/play/$fileId"
                        params={{ fileId: target.fileId }}
                        search={{ sub_site: c.site, sub_id: c.id, sub_lang: c.lang }}
                        className="sb-link"
                        title={c.site === 'opensubtitles' ? 'Counts as one of OpenSubtitles’ daily downloads.' : undefined}
                      >
                        <LineIcon name="play" size={13} inherit />
                        Preview
                      </Link>
                    </div>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </div>
      <div className="sb-panel-foot">
        <Button size="sm" variant="secondary" disabled={!data && !error} onClick={again}>
          Search again
        </Button>
      </div>
    </div>
  );
}
