/**
 * @file TitleHero.tsx
 * @description The top of a library title's page, drawn by HeroShell (backdrop, logo, facts, ratings, the Trailer
 * button that plays in the hero), with the title's actions. Play is the one coral button (resume, or the next unwatched episode with a file). Follow
 * is a menu on a series (all episodes, only new ones, the latest season) and a switch on a film; stopping takes
 * effect at once and offers Undo. The quality profile is a menu of the profiles; Search now starts an automatic
 * search; the … menu holds the rest (choose a release, refresh, look for files again, report a problem, remove).
 * Used by: TitleScreen.
 */
import { useState } from 'react';
import type { ContextMenuItem } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { Profile, TitleDetails } from '@/api/types';
import { toast } from '@/stores/toast';
import type { TitleActions } from './actions';
import { MenuButton } from './controls';
import { HeroShell } from './HeroShell';
import { PlayLink } from './play';
import { playTarget } from './playing';
import { heroMeta } from './words';

interface TitleHeroProps {
  actions: TitleActions;
  profiles: Profile[] | null;
  onRemove: () => void;
  /** TMDB's half of the page (the trailer, the IMDb id when the library has none), when it has arrived. */
  details?: TitleDetails | null;
}

export function TitleHero({ actions, profiles, onRemove, details }: TitleHeroProps) {
  const { page, run, setPage, reload } = actions;
  const t = page.title;
  const [playing, setPlaying] = useState(false);
  const target = playTarget(page);
  const regular = page.seasons.filter((s) => s.number > 0).length;
  // The ratings show as pills, so the facts line leaves TMDB's score out.
  const meta = heroMeta({ ...t, rating: 0 }, regular);
  const trailer = details?.videos?.find((v) => v.type === 'Trailer')?.key ?? (page.extra.trailer || undefined);

  const follow = (seasons: 'all' | 'future' | 'latest', done: string) =>
    void run(() => reel.updateTitle(t.id, { following: true, seasons }), done).then((p) => p && setPage(p));

  // Stopping is undone by following again with no episode followed, then the ones that were, so the marks come back.
  const unfollow = async () => {
    const before = page.seasons.flatMap((s) => s.episodes).filter((e) => e.following).map((e) => e.id);
    try {
      setPage(await reel.updateTitle(t.id, { following: false }));
    } catch (err) {
      toast.error(messageOf(err));
      return;
    }
    toast(`Reel stops looking for ${t.title}.`, {
      label: 'Undo',
      run: () =>
        void run(async () => {
          let p = await reel.updateTitle(t.id, { following: true, seasons: t.kind === 'series' ? 'none' : undefined });
          if (t.kind === 'series' && before.length > 0) p = await reel.setFollowing(t.id, { episodes: Object.fromEntries(before.map((id) => [id, true])) });
          return p;
        }).then((p) => p && setPage(p)),
    });
  };

  const followItems = (): ContextMenuItem[] => {
    const list: ContextMenuItem[] = [
      { id: 'all', heading: 'Follow', label: 'All episodes', line: 'listchecks', onClick: () => follow('all', 'Reel looks for every episode.') },
      { id: 'future', label: 'Only new episodes', line: 'upcoming', onClick: () => follow('future', 'Reel looks for new episodes as they air.') },
      { id: 'latest', label: 'Latest season', line: 'calendarrange', onClick: () => follow('latest', 'Reel looks for the latest season and what comes after it.') },
    ];
    if (t.following) list.push({ id: 'stop', label: 'Stop following', line: 'close', variant: 'danger', divider: true, onClick: () => void unfollow() });
    return list;
  };

  const profileItems = (): ContextMenuItem[] =>
    (profiles ?? []).map((p, i) => ({
      id: p.id,
      heading: i === 0 ? 'Quality profile' : undefined,
      label: p.name,
      checked: p.id === t.profile_id,
      onClick: () => {
        if (p.id !== t.profile_id) void run(() => reel.updateTitle(t.id, { profile_id: p.id }), `${t.title} now uses ${p.name}.`).then((r) => r && setPage(r));
      },
    }));

  const moreItems = (): ContextMenuItem[] => {
    const list: ContextMenuItem[] = [];
    if (t.kind === 'film') list.push({ id: 'choose', label: 'Choose release…', line: 'listchecks', onClick: () => actions.chooseRelease({ label: t.title }) });
    const filmFile = t.kind === 'film' ? page.files[0] : undefined;
    if (filmFile) list.push({ id: 'subs', label: 'Fix subtitles…', line: 'text', onClick: () => actions.fixSubtitles(filmFile.id) });
    list.push(
      { id: 'refresh', label: 'Refresh metadata', line: 'refresh', onClick: () => void run(() => reel.refreshTitle(t.id), 'Metadata refreshed from TMDB.').then((p) => p && setPage(p)) },
      {
        id: 'rescan',
        label: 'Look for files again',
        line: 'folder',
        onClick: () =>
          void run(
            () => reel.rescanTitle(t.id),
            (r) => (r.added || r.gone ? `${r.added} new, ${r.gone} gone.` : 'The files on disk match the library.'),
          ).then(() => reload()),
      },
    );
    if (page.files.length > 0) {
      list.push({ id: 'report', label: 'Report a problem…', line: 'flag', onClick: () => actions.reportProblem() });
    }
    if (trailer) list.push({ id: 'trailer', label: 'Watch the trailer', line: 'play', onClick: () => setPlaying(true) });
    list.push({ id: 'remove', label: 'Remove from library…', line: 'trash', variant: 'danger', divider: true, onClick: onRemove });
    return list;
  };

  return (
    <HeroShell
      title={t.title}
      backdrop={t.backdrop}
      poster={t.poster}
      logo={t.logo}
      meta={meta}
      rating={t.rating}
      votes={t.votes}
      imdbId={t.imdb_id || details?.imdb_id}
      trailer={trailer}
      playing={playing}
      onPlaying={setPlaying}
    >
          {target && (
            <PlayLink fileId={target.fileId} episodeId={target.episode?.id} className="ti-hbtn primary" title={target.note || undefined}>
              <LineIcon name="play" size={16} inherit />
              {target.label}
              {target.note && <span className="ti-hbtn-note">· {target.note}</span>}
            </PlayLink>
          )}
          {t.kind === 'series' ? (
            <MenuButton items={followItems} label={`Follow ${t.title}`} className="ti-hbtn">
              <LineIcon name="bell" size={16} inherit />
              {t.following ? 'Following' : 'Follow'}
              <LineIcon name="chevrondown" size={14} inherit />
            </MenuButton>
          ) : (
            <button
              type="button"
              className="ti-hbtn"
              aria-pressed={t.following}
              onClick={() => (t.following ? void unfollow() : void run(() => reel.updateTitle(t.id, { following: true }), `Reel looks for ${t.title}.`).then((p) => p && setPage(p)))}
            >
              <LineIcon name="bell" size={16} inherit />
              {t.following ? 'Following' : 'Follow'}
            </button>
          )}
          <MenuButton items={profileItems} label="Quality profile" ariaLabel={`Quality profile: ${page.profile || 'none'}`} className="ti-hbtn">
            {page.profile || 'Quality'}
            <LineIcon name="chevrondown" size={14} inherit />
          </MenuButton>
          <button type="button" className="ti-hbtn search" onClick={() => actions.searchNow(t.title)} aria-label="Search now">
            <LineIcon name="search" size={16} inherit />
            <span className="ti-hbtn-label">Search now</span>
          </button>
          <MenuButton items={moreItems} label={`More for ${t.title}`} ariaLabel={`More for ${t.title}`} className="ti-hbtn round">
            <LineIcon name="more" size={18} inherit />
          </MenuButton>
    </HeroShell>
  );
}
