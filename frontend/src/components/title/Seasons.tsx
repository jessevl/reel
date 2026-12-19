/**
 * @file Seasons.tsx
 * @description A series' seasons: scrolling tabs (Specials last, as the server sorts them; arrow keys move between
 * them), then the chosen season's line (on disk, watched, size), its actions (Search season, and a menu with Follow,
 * Choose a season pack, Mark watched or unwatched) and its episodes. It opens on the season of the episode Play would
 * start, else the latest season that has aired.
 * Used by: TitleScreen.
 */
import { useRef, useState, type KeyboardEvent } from 'react';
import clsx from 'clsx';
import { Button, type ContextMenuItem } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { reel } from '@/api/reel';
import type { SeasonView } from '@/api/types';
import { bytes } from '@/lib/format';
import type { TitleActions } from './actions';
import { MenuButton } from './controls';
import { EpisodeRow } from './EpisodeRow';
import { playTarget } from './playing';
import { seasonName } from './words';

function firstSeason(seasons: SeasonView[], playing: number | null): number | null {
  if (seasons.length === 0) return null;
  if (playing !== null && seasons.some((s) => s.number === playing)) return playing;
  const aired = seasons.filter((s) => s.number > 0 && s.aired > 0);
  if (aired.length > 0) return aired[aired.length - 1].number;
  return (seasons.find((s) => s.number > 0) ?? seasons[0]).number;
}

export function Seasons({ actions }: { actions: TitleActions }) {
  const { page, run, setPage, reload } = actions;
  const target = playTarget(page);
  const [chosen, setChosen] = useState<number | null>(() => firstSeason(page.seasons, target?.episode?.season ?? null));
  const tabs = useRef<HTMLDivElement>(null);

  if (page.seasons.length === 0) {
    return <p className="ti-quiet">TMDB lists no seasons for this series yet.</p>;
  }
  const season = page.seasons.find((s) => s.number === chosen) ?? page.seasons[0];
  const titleId = page.title.id;
  const name = seasonName(season);
  const size = season.episodes.reduce((sum, e) => sum + (e.file?.size ?? 0), 0);
  const episodes = [...season.episodes].sort((a, b) => a.number - b.number);
  const allWatched = season.episodes.length > 0 && season.watched >= season.episodes.length;

  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const at = page.seasons.findIndex((s) => s.number === season.number);
    const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
    let next = -1;
    if (step) next = (at + step + page.seasons.length) % page.seasons.length;
    else if (e.key === 'Home') next = 0;
    else if (e.key === 'End') next = page.seasons.length - 1;
    if (next < 0) return;
    e.preventDefault();
    setChosen(page.seasons[next].number);
    tabs.current?.querySelectorAll<HTMLElement>('[role="tab"]')[next]?.focus();
  };

  const seasonItems = (): ContextMenuItem[] => [
    {
      id: 'follow',
      label: season.following ? `Stop following ${name.toLowerCase()}` : `Follow ${name.toLowerCase()}`,
      line: 'bell',
      onClick: () =>
        void run(() => reel.setFollowing(titleId, { seasons: { [String(season.number)]: !season.following } }), season.following ? `Reel stops looking for ${name.toLowerCase()}.` : `Reel looks for ${name.toLowerCase()}.`).then(
          (p) => p && setPage(p),
        ),
    },
    { id: 'pack', label: 'Choose a season pack…', line: 'listchecks', onClick: () => actions.chooseRelease({ label: name, season: season.number }) },
    {
      id: 'watched',
      label: allWatched ? 'Mark season unwatched' : 'Mark season watched',
      line: 'checkdouble',
      divider: true,
      onClick: () =>
        void run(() => reel.markWatched({ title_id: titleId, season: season.number, watched: !allWatched })).then(() => reload()),
    },
  ];

  const facts = [
    `${season.have} of ${season.number === 0 ? season.episodes.length : season.aired} on disk`,
    season.watched > 0 ? `${season.watched} watched` : '',
    size > 0 ? bytes(size) : '',
    season.following ? '' : 'not followed',
  ].filter(Boolean);

  return (
    <section className="ti-seasons" aria-label="Seasons and episodes">
      <div className="ti-tabs" role="tablist" aria-label="Seasons" ref={tabs} onKeyDown={onKey}>
        {page.seasons.map((s) => {
          const on = s.number === season.number;
          return (
            <button
              key={s.id || s.number}
              type="button"
              role="tab"
              id={`season-tab-${s.number}`}
              aria-selected={on}
              aria-controls="season-panel"
              tabIndex={on ? 0 : -1}
              className={clsx('ti-tab', on && 'on')}
              onClick={() => setChosen(s.number)}
            >
              {seasonName(s)}
            </button>
          );
        })}
      </div>
      <div id="season-panel" role="tabpanel" aria-labelledby={`season-tab-${season.number}`} className="ti-season">
        <div className="ti-season-head">
          <p className="ti-season-facts">{facts.join(' · ')}</p>
          <div className="ti-season-acts">
            <Button size="sm" variant="secondary" icon={<LineIcon name="search" size={15} inherit />} onClick={() => actions.searchNow(name, undefined, season.number)}>
              Search season
            </Button>
            <MenuButton items={seasonItems} label={`Actions for ${name}`} ariaLabel={`More for ${name}`} className="ti-round">
              <LineIcon name="more" size={18} inherit />
            </MenuButton>
          </div>
        </div>
        {season.overview && <p className="ti-season-overview">{season.overview}</p>}
        {episodes.length === 0 ? (
          <p className="ti-quiet">No episodes are listed for {name.toLowerCase()} yet.</p>
        ) : (
          <ul className="ti-eps">
            {episodes.map((e) => (
              <EpisodeRow key={e.id} episode={e} actions={actions} current={target?.episode?.id === e.id} />
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}
