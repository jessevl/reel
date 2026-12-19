/**
 * @file SubtitlesView.tsx
 * @description Activity › Subtitles: what lacks a language the household wants, and why. A filter (Missing, Below the
 * pass mark, Problems), when the next search runs and Search all now; one row per film or series season with its
 * poster, the episodes, the line that says why, a chip per language (red missing, amber below the pass mark, green
 * there) and Choose…, which opens the subtitle chooser beside the list; then the sites and how each is doing.
 * Rules: the list reloads every 60 s, and every 5 s while a "Search all now" runs; Use in the chooser reloads it.
 * Used by: ActivityScreen (the Subtitles segment), through SubtitleSplit for the panel.
 */
import { useCallback, useEffect, useState } from 'react';
import clsx from 'clsx';
import { Link } from '@tanstack/react-router';
import { Button, Segmented, type SegmentedOption } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { imageUrl, messageOf } from '@/api/client';
import { reelSubtitles } from '@/api/reel';
import type { SubtitleFilter, SubtitleMissing, SubtitleSite } from '@/api/types';
import { languageName } from '@/components/settings/languages';
import { Empty, Loading } from '@/components/ui/Empty';
import { toast } from '@/stores/toast';
import type { SubtitleTarget } from './SubtitlePanel';
import { langChip, langStateWord, siteState, whenNext } from './words';
import './subtitles.css';

const FILTER_NAMES: Record<SubtitleFilter, string> = { missing: 'Missing', below: 'Below the pass mark', problems: 'Problems' };

interface Props {
  /** The group whose chooser is open (its key). */
  open: string | null;
  onChoose: (key: string, target: SubtitleTarget) => void;
  /** Bumped by the screen after a subtitle was put in place. */
  fresh: number;
}

export function SubtitlesView({ open, onChoose, fresh }: Props) {
  const [filter, setFilter] = useState<SubtitleFilter>('missing');
  const [data, setData] = useState<SubtitleMissing | null>(null);
  const [error, setError] = useState('');
  const [sites, setSites] = useState<SubtitleSite[] | null>(null);
  const [tick, setTick] = useState(0);
  const reload = useCallback(() => setTick((n) => n + 1), []);

  useEffect(() => {
    let alive = true;
    reelSubtitles.missing(filter).then(
      (m) => {
        if (!alive) return;
        setData(m);
        setError('');
      },
      (err: unknown) => alive && setError(messageOf(err)),
    );
    reelSubtitles.sites().then(
      (r) => alive && setSites(r.sites),
      () => undefined,
    );
    return () => {
      alive = false;
    };
  }, [filter, tick, fresh]);

  const searching = data?.searching ?? false;
  useEffect(() => {
    const t = window.setInterval(() => {
      if (!document.hidden) reload();
    }, searching ? 5_000 : 60_000);
    return () => window.clearInterval(t);
  }, [searching, reload]);

  const searchAll = async () => {
    try {
      const r = await reelSubtitles.searchAll();
      toast(r.started ? (r.files === 1 ? 'Searching 1 file for subtitles.' : `Searching ${r.files} files for subtitles.`) : 'A search for subtitles is already running.');
      reload();
    } catch (err) {
      toast.error(messageOf(err));
    }
  };

  const options: SegmentedOption<SubtitleFilter>[] = (['missing', 'below', 'problems'] as const).map((f) => ({
    id: f,
    label: data ? `${FILTER_NAMES[f]} ${data.counts[f]}` : FILTER_NAMES[f],
  }));
  const next = data?.next_search ? whenNext(data.next_search) : '';

  let list;
  if (!data) {
    list = error ? (
      <Empty picture="error" icon="warning" title="The subtitle list did not load" action={<Button size="sm" variant="secondary" onClick={reload}>Try again</Button>}>
        {error}
      </Empty>
    ) : (
      <Loading label="Loading subtitles…" />
    );
  } else if (data.groups.length === 0) {
    list = (
      <Empty picture="tonight" icon="check" title={filter === 'missing' ? 'No subtitles missing' : filter === 'below' ? 'Nothing below the pass mark' : 'No subtitle problems'}>
        {filter === 'missing'
          ? 'Every file has the languages you want, or Reel is still looking. New files are searched within the hour.'
          : filter === 'below'
            ? 'When the sites only have subtitles that score under the pass mark, they show here so you can choose one yourself.'
            : 'When someone reports a subtitle problem while watching, it shows here.'}
      </Empty>
    );
  } else {
    list = (
      <ul className="reel-list m-0 list-none p-0">
        {data.groups.map((g) => {
          const label = g.episodes ? `${g.title} · ${g.episodes}` : g.title;
          const target: SubtitleTarget = { fileId: g.file_id, lang: g.lang, label: g.episodes ? `${g.title} ${g.episodes}` : g.title, langs: g.langs.map((l) => l.lang) };
          return (
            <li key={g.key} className={clsx('sb-row', open === g.key && 'cur')} aria-current={open === g.key ? 'true' : undefined}>
              <div className="sb-poster">{g.poster && <img src={imageUrl(g.poster, 'w92')} alt="" loading="lazy" />}</div>
              <div className="min-w-0">
                <div className="sb-row-name">
                  <Link to="/title/$id" params={{ id: g.title_id }}>
                    {label}
                  </Link>
                </div>
                <div className="sb-row-line">{g.reason}</div>
              </div>
              <div className="sb-row-langs">
                {g.langs.map((l) => (
                  <span key={l.lang} className="reel-chip" data-state={langChip(l.state)} title={`${languageName(l.lang)}: ${langStateWord(l.state)}`}>
                    {languageName(l.lang)}
                  </span>
                ))}
              </div>
              <Button size="sm" variant="secondary" className="sb-choose" onClick={() => onChoose(g.key, target)} aria-label={`Choose subtitles for ${label}`}>
                Choose…
              </Button>
            </li>
          );
        })}
      </ul>
    );
  }

  return (
    <section aria-label="Subtitles">
      <div className="sb-tools">
        <Segmented label="Show" options={options} value={filter} onChange={setFilter} />
        <span className="sb-grow" />
        {searching ? <span className="sb-next">Searching now…</span> : next && <span className="sb-next">Next search {next}</span>}
        <Button size="sm" variant="secondary" onClick={() => void searchAll()} disabled={searching}>
          <LineIcon name="refresh" size={14} inherit />
          Search all now
        </Button>
      </div>
      {list}
      {sites && <SiteChips sites={sites} />}
    </section>
  );
}

/** The sites card: each site with its state; changing them lives in Settings › Subtitles. */
export function SiteChips({ sites }: { sites: SubtitleSite[] }) {
  return (
    <div className="sb-sites">
      <h3>Sites</h3>
      <div className="sb-sites-list">
        {sites.map((s) => {
          const st = siteState(s.state);
          return (
            <span key={s.id} className="sb-site-pill">
              <b>{s.name}</b>
              <span className="reel-chip" data-state={st.chip}>
                {st.label}
              </span>
            </span>
          );
        })}
      </div>
      <p>
        Turn sites on or off and set the OpenSubtitles key in <Link to="/settings/$section" params={{ section: 'subtitles' }} className="underline underline-offset-2">Settings › Subtitles</Link>.
      </p>
    </div>
  );
}
