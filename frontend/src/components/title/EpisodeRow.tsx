/**
 * @file EpisodeRow.tsx
 * @description One episode of a series page: its still (a play link when the file is there), number, name, the line
 * that says what is on disk or why not, the person's own progress, the state chip (with the download's progress) and
 * its menu. The menu opens from the … button, a right click, a long press or Shift+F10, and holds every action on
 * the episode: Play, Search, Choose release, Mark watched (or up to here), Follow, Fix subtitles, Report a problem, Delete file.
 * The row of the episode Play would start is the current item (coral inset bar).
 * Used by: Seasons.
 */
import clsx from 'clsx';
import { useContextMenu, type ContextMenuItem } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { reel } from '@/api/reel';
import type { EpisodeView } from '@/api/types';
import { Picture } from '@/components/ui/Picture';
import { StateChip } from '@/components/ui/StateChip';
import { shortCode } from '@/lib/format';
import type { TitleActions } from './actions';
import { PlayLink } from './play';
import { usePlay } from './playing';
import { episodeLine, timeLeft } from './words';

interface EpisodeRowProps {
  episode: EpisodeView;
  actions: TitleActions;
  current: boolean;
}

export function EpisodeRow({ episode: e, actions, current }: EpisodeRowProps) {
  const play = usePlay();
  const { page, run, setPage, reload } = actions;
  const titleId = page.title.id;
  const code = shortCode(e.season, e.number);
  const name = e.name || `Episode ${e.number}`;
  const label = `${code} ${name}`;
  const partly = !e.watched && e.position > 0 && e.duration > 0;

  const items = (): ContextMenuItem[] => {
    const list: ContextMenuItem[] = [];
    if (e.file_id) list.push({ id: 'play', label: partly ? 'Resume' : 'Play', line: 'play', onClick: () => play(e.file_id, e.id) });
    list.push(
      { id: 'search', label: e.file_id ? 'Search for a better release' : 'Search now', line: 'search', onClick: () => actions.searchNow(code, [e.id]) },
      { id: 'choose', label: 'Choose release…', line: 'listchecks', onClick: () => actions.chooseRelease({ label: code, episodeIds: [e.id] }) },
      {
        id: 'watched',
        label: e.watched ? 'Mark unwatched' : 'Mark watched',
        line: 'check',
        divider: true,
        onClick: () => void run(() => reel.markWatched({ title_id: titleId, episode_ids: [e.id], watched: !e.watched })).then(() => reload()),
      },
    );
    if (e.season > 0 && !e.watched) {
      list.push({
        id: 'upto',
        label: 'Mark watched up to here',
        line: 'checkdouble',
        onClick: () => void run(() => reel.markWatched({ title_id: titleId, up_to: e.id, watched: true }), (r) => (r.changed === 1 ? '1 episode marked watched.' : `${r.changed} episodes marked watched.`)).then(() => reload()),
      });
    }
    list.push({
      id: 'follow',
      label: e.following ? 'Stop following this episode' : 'Follow this episode',
      line: 'bell',
      onClick: () =>
        void run(() => reel.setFollowing(titleId, { episodes: { [e.id]: !e.following } }), e.following ? `Reel stops looking for ${code}.` : `Reel looks for ${code}.`).then((p) => p && setPage(p)),
    });
    if (e.file_id) {
      const fileId = e.file_id;
      list.push({ id: 'subs', label: 'Fix subtitles…', line: 'text', onClick: () => actions.fixSubtitles(fileId) });
    }
    if (e.file_id) list.push({ id: 'report', label: 'Report a problem…', line: 'flag', onClick: () => actions.reportProblem(e.id) });
    if (e.file) {
      const file = e.file;
      list.push({ id: 'delete', label: 'Delete file…', line: 'trash', variant: 'danger', divider: true, onClick: () => actions.askDeleteFile(file, label) });
    }
    return list;
  };
  const menu = useContextMenu(items, { label: `Actions for ${label}` });

  const still = <Picture path={e.still} size="w300" shape="wide" alt="" fallback={e.file_id ? '' : code} progress={partly ? e.position / e.duration : undefined} />;

  // The menu is a sibling, not a child: events inside it (a portal) would otherwise bubble into the row's handlers.
  return (
    <>
    <li className={clsx('ti-ep', current && 'cur', menu.isOpen && 'menu-open')} aria-current={current ? 'true' : undefined} {...menu.triggerProps}>
      <div className="ti-ep-still">
        {e.file_id ? (
          <PlayLink fileId={e.file_id} episodeId={e.id} aria-label={`${partly ? 'Resume' : 'Play'} ${label}`} className="ti-ep-play">
            {still}
            <span className="ti-ep-playmark" aria-hidden="true">
              <LineIcon name="play" size={16} inherit />
            </span>
          </PlayLink>
        ) : (
          still
        )}
      </div>
      <span className="ti-ep-no reel-mono">{String(e.number).padStart(2, '0')}</span>
      <div className="ti-ep-text">
        <div className="ti-ep-name">{name}</div>
        <div className="ti-ep-line">{episodeLine(e)}</div>
        {e.grab && e.grab.state === 'downloading' && (
          <div className="reel-meter ti-ep-meter" role="progressbar" aria-label={`Download of ${code}`} aria-valuenow={Math.round(e.grab.progress)} aria-valuemin={0} aria-valuemax={100}>
            <i style={{ width: `${Math.min(100, e.grab.progress)}%` }} />
          </div>
        )}
        {partly && <div className="ti-ep-line">{timeLeft(e.position, e.duration)}</div>}
      </div>
      <div className="ti-ep-state">
        {e.watched ? (
          <span className="ti-watched">
            <LineIcon name="check" size={14} inherit />
            Watched
          </span>
        ) : (
          <StateChip state={e.state} progress={e.grab?.progress} />
        )}
      </div>
      <button
        type="button"
        className="ti-round"
        aria-label={`More for ${label}`}
        aria-haspopup="menu"
        aria-expanded={menu.isOpen}
        onClick={(ev) => (menu.isOpen ? menu.close() : menu.open(ev.currentTarget))}
      >
        <LineIcon name="more" size={18} inherit />
      </button>
    </li>
    {menu.menu}
    </>
  );
}
