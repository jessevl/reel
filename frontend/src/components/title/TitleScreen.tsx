/**
 * @file TitleScreen.tsx
 * @description The library half of a title's page (/title/$kind/$tmdbId, or /title/$id for a folder without a TMDB
 * number): the hero with Play, the ratings, the Trailer button and the title's actions, a folder that still needs a
 * match, the overview, downloads in flight, then the seasons and episodes (series) or the file (film), where it
 * streams, the cast (links to person pages, See all), trailers and clips, and titles like it. TMDB's details (videos,
 * the whole cast and crew) arrive beside the library's page and fill in when they come. "Choose release" opens the release panel beside the
 * page (a sheet on a phone); "Fix subtitles…" opens the subtitle chooser there, also from the URL
 * (`?subtitles=<fileId>[&lang=nl]`, which Activity and subtitle problems link to).
 * Rules it holds: the page refreshes every 10 s while a download runs or a search started by hand is under a minute
 * old, and not at all otherwise; an action that answers with the page puts it in place at once; removing a title and
 * deleting a file ask first (everything else takes effect at once). Each title gets a fresh view (keyed by id), so
 * the chosen season and an open panel never carry over to another title. Report a problem opens its dialog from the
 * hero's … menu, an episode's menu or a film file's menu.
 * Used by: TitleRoute.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { Button } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { useIsMobile } from '@frameer/shell';
import { reel } from '@/api/reel';
import { ApiError, messageOf } from '@/api/client';
import type { FileBrief, Profile, TitleDetails, TitlePage } from '@/api/types';
import { Page } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { StateChip } from '@/components/ui/StateChip';
import { bytes, day } from '@/lib/format';
import { toast } from '@/stores/toast';
import type { TitleActions } from './actions';
import { ConfirmDialog } from './controls';
import { FilmFiles } from './FilmFiles';
import { Grabs } from './Grabs';
import { useLive } from './live';
import { NeedsMatch } from './NeedsMatch';
import { ReleasePanel, type ReleaseTarget } from './ReleasePanel';
import { ReportDialog } from '@/components/problems/ReportDialog';
import { Seasons } from './Seasons';
import { CastRow } from './People';
import { Recommendations, WhereToWatch } from './TitleExtras';
import { VideosRow } from './Videos';
import { TitleHero } from './TitleHero';
import { isFuture } from './words';
import { SubtitlePanel } from '@/components/subtitles/SubtitlePanel';
import './title.css';
import { Clamp } from '@/components/ui/Clamp';

const FAST = 10_000;
const SEARCH_WATCH = 60_000;

interface TitleScreenProps {
  id: string;
  /** The page the caller already loaded (shown at once, then kept fresh). */
  initial?: TitlePage | null;
  /** TMDB's details of the title, when they have arrived. */
  details?: TitleDetails | null;
  /** `?subtitles=<fileId>`: open the subtitle chooser for that file, in `lang` when given. */
  subtitles?: string;
  lang?: string;
}

export function TitleScreen({ id, initial, details, subtitles, lang }: TitleScreenProps) {
  return <TitleView key={id} id={id} initial={initial ?? null} details={details ?? null} subtitles={subtitles} lang={lang} />;
}

/** True while something on the page is moving: a download, an import, a queued grab. */
function moving(page: TitlePage | null): boolean {
  return !!page && page.grabs.length > 0;
}

function TitleView({ id, initial, details, subtitles, lang }: { id: string; initial: TitlePage | null; details: TitleDetails | null; subtitles?: string; lang?: string }) {
  const phone = useIsMobile();
  const navigate = useNavigate();
  const [searching, setSearching] = useState(false);
  const searchTimer = useRef<number | undefined>(undefined);
  const live = useLive(() => reel.title(id), (page) => (moving(page) || searching ? FAST : null), initial);
  const [profiles, setProfiles] = useState<Profile[] | null>(null);
  const [release, setRelease] = useState<ReleaseTarget | null>(null);
  const [removing, setRemoving] = useState(false);
  const [alsoFiles, setAlsoFiles] = useState(false);
  const [deleting, setDeleting] = useState<{ file: FileBrief; label: string } | null>(null);
  const [reporting, setReporting] = useState<{ episodeId?: string } | null>(null);

  useEffect(() => {
    let alive = true;
    reel
      .profiles()
      .then((r) => alive && setProfiles(r.profiles))
      .catch(() => alive && setProfiles([]));
    return () => {
      alive = false;
      window.clearTimeout(searchTimer.current);
    };
  }, []);

  const { reload, setData } = live;
  const closeRelease = useCallback(() => setRelease(null), []);
  // The subtitle chooser lives in the URL, so a link can open it and Back closes it.
  const fixSubtitles = useCallback(
    (fileId: string, l?: string) => {
      setRelease(null);
      void navigate({ to: '/title/$id', params: { id }, search: { subtitles: fileId, lang: l } });
    },
    [navigate, id],
  );
  const closeSubtitles = useCallback(() => void navigate({ to: '/title/$id', params: { id }, search: {}, replace: true }), [navigate, id]);
  const onGrabbed = useCallback(() => void reload(), [reload]);

  const page = live.data;
  if (!page) {
    const missing = live.error instanceof ApiError && live.error.status === 404;
    const body = live.error ? (
      missing ? (
        <Empty picture="nothing-found" icon="search" title="Not in the library" action={<Link to="/discover">Find it in Discover</Link>}>
          This title was removed, or the link is old.
        </Empty>
      ) : (
        <Empty picture="error" icon="warning" title="This page did not load" action={<Button size="sm" variant="secondary" onClick={() => void reload()}>Try again</Button>}>
          {messageOf(live.error)}
        </Empty>
      )
    ) : (
      <Loading />
    );
    return <Page title={missing ? 'Not found' : 'Title'}>{body}</Page>;
  }

  const t = page.title;
  const series = t.kind === 'series';

  const run: TitleActions['run'] = async (work, done) => {
    try {
      const result = await work();
      if (done) toast(typeof done === 'function' ? done(result) : done);
      return result;
    } catch (err) {
      toast.error(messageOf(err));
      return undefined;
    }
  };

  const actions: TitleActions = {
    page,
    setPage: setData,
    reload,
    run,
    chooseRelease: (target) => {
      if (subtitles) closeSubtitles();
      setRelease(target);
    },
    fixSubtitles: (fileId) => fixSubtitles(fileId),
    searchNow: (label, episodeIds, season) => {
      void run(() => reel.search(t.id, episodeIds, season), `Searching for ${label}. A download shows up here and in Activity.`).then((r) => {
        if (!r) return;
        // Refresh fast for a minute, so a grab the search makes shows without a reload.
        setSearching(true);
        window.clearTimeout(searchTimer.current);
        searchTimer.current = window.setTimeout(() => setSearching(false), SEARCH_WATCH);
      });
    },
    askDeleteFile: (file, label) => setDeleting({ file, label }),
    reportProblem: (episodeId) => setReporting({ episodeId }),
  };

  const remove = async () => {
    try {
      await reel.removeTitle(t.id, alsoFiles);
    } catch (err) {
      toast.error(messageOf(err));
      return;
    }
    setRemoving(false);
    toast(alsoFiles ? `${t.title} was removed and its files moved to the replaced folder.` : `${t.title} was removed. Its files stay on disk.`);
    void navigate({ to: series ? '/series' : '/films' });
  };

  const deleteFile = async () => {
    if (!deleting) return;
    try {
      await reel.deleteFile(deleting.file.id);
    } catch (err) {
      toast.error(messageOf(err));
      return;
    }
    toast(`The file of ${deleting.label} moved to the replaced folder.`);
    setDeleting(null);
    void reload();
  };

  const onDisk = page.files.reduce((sum, f) => sum + f.size, 0);
  const regular = page.seasons.filter((s) => s.number > 0);
  const have = regular.reduce((n, s) => n + s.have, 0);
  const aired = regular.reduce((n, s) => n + s.aired, 0);
  const footRight = [series ? `${have} of ${aired} episodes on disk` : page.files.length ? 'On disk' : 'Not on disk yet', onDisk ? bytes(onDisk) : ''].filter(Boolean).join(' · ');

  const facts: [string, string][] = [];
  if (series && t.next_air) facts.push(['Next episode', day(t.next_air)]);
  if (t.status) facts.push(['Status', t.status]);
  if (!series && t.release_date) facts.push([isFuture(t.release_date) ? 'In cinemas' : 'Released', day(t.release_date)]);
  if (!series && t.digital_release) facts.push([isFuture(t.digital_release) ? 'Digital release' : 'Out digitally', day(t.digital_release)]);
  if (page.extra.collection) facts.push(['Collection', page.extra.collection]);
  if (t.original_title && t.original_title !== t.title) facts.push(['Original title', t.original_title]);

  const content = (
    <>
      <TitleHero actions={actions} profiles={profiles} onRemove={() => setRemoving(true)} details={details} />
      <div className="reel-page ti-page">
        {t.match === 'needs_match' && <NeedsMatch actions={actions} />}
        {(t.overview || t.tagline || facts.length > 0) && (
          <section className="ti-about" aria-label="About">
            <div>
              {t.tagline && <p className="ti-tagline">{t.tagline}</p>}
              {t.overview && <Clamp text={t.overview} lines={phone ? 5 : 6} className="ti-overview" />}
            </div>
            {facts.length > 0 && (
              <dl className="ti-facts">
                {facts.map(([k, v]) => (
                  <div key={k}>
                    <dt>{k}</dt>
                    <dd>{v}</dd>
                  </div>
                ))}
              </dl>
            )}
          </section>
        )}
        <Grabs page={page} />
        {series ? (
          <Seasons actions={actions} />
        ) : (
          <section aria-labelledby="ti-file-h">
            <div className="reel-row-head">
              <h2 id="ti-file-h">{page.files.length > 1 ? 'Files' : 'File'}</h2>
            </div>
            <FilmFiles actions={actions} />
          </section>
        )}
        <WhereToWatch extra={page.extra} />
        <CastRow title={t.title} cast={details?.cast ?? page.extra.cast} crew={details?.crew} creators={page.extra.creators} />
        <VideosRow videos={details?.videos} title={t.title} backdrop={t.backdrop} />
        <Recommendations extra={page.extra} />
      </div>
    </>
  );

  const dialogs = (
    <>
      <ConfirmDialog
        open={removing}
        title={`Remove ${t.title}?`}
        action="Remove"
        onCancel={() => {
          setRemoving(false);
          setAlsoFiles(false);
        }}
        onConfirm={remove}
      >
        <p>It leaves the library and Reel stops looking for it. Everyone's progress on it is forgotten.</p>
        {page.files.length > 0 && (
          <label className="ti-check">
            <input type="checkbox" checked={alsoFiles} onChange={(e) => setAlsoFiles(e.target.checked)} />
            <span>
              Also delete the files ({bytes(onDisk)}). They move to the replaced folder and are purged later.
            </span>
          </label>
        )}
      </ConfirmDialog>
      <ConfirmDialog open={deleting !== null} title="Delete this file?" action="Delete file" onCancel={() => setDeleting(null)} onConfirm={deleteFile}>
        {deleting && (
          <>
            <p>
              The file of {deleting.label} moves to the library's replaced folder and is purged later. Reel looks for it again if it is followed.
            </p>
            <p className="reel-mono ti-break text-[12px]">{deleting.file.path}</p>
          </>
        )}
      </ConfirmDialog>
      {reporting && <ReportDialog page={page} episodeId={reporting.episodeId} onClose={() => setReporting(null)} onSent={() => void reload()} />}
    </>
  );

  const panel = subtitles ? (
    <SubtitlePanel target={{ fileId: subtitles, lang: lang ?? '' }} onClose={closeSubtitles} onUsed={onGrabbed} onLang={(l) => fixSubtitles(subtitles, l)} />
  ) : (
    <ReleasePanel titleId={t.id} target={release} profile={page.profile} onClose={closeRelease} onGrabbed={onGrabbed} />
  );

  if (phone) {
    return (
      <div className="reel-scroll ti-phone">
        <Link to={series ? '/series' : '/films'} className="ti-back" aria-label={series ? 'Back to Series' : 'Back to Films'}>
          <LineIcon name="chevronleft" size={20} inherit />
        </Link>
        {content}
        {panel}
        {dialogs}
      </div>
    );
  }

  return (
    <div className="ti-split">
      <div className="ti-main">
        <Page
          title={t.title}
          count={t.year ? `${series ? 'Series' : 'Film'} · ${t.year}` : series ? 'Series' : 'Film'}
          actions={<StateChip state={page.state} progress={page.grabs[0]?.progress} />}
          parent={series ? { label: 'Series', href: '/series' } : { label: 'Films', href: '/films' }}
          statusRight={footRight}
          bleed
        >
          {content}
        </Page>
      </div>
      {panel}
      {dialogs}
    </div>
  );
}
