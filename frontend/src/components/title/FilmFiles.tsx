/**
 * @file FilmFiles.tsx
 * @description A film's file(s): quality, the media summary, size, length, audio and subtitle languages and where it
 * lies on disk, with Play and a menu (look for a better release, subtitles, report a problem, delete). Without a file it says why: the
 * digital release is still to come (Reel starts looking then), it is in cinemas, or it is wanted and not found yet.
 * Used by: TitleScreen.
 */
import { Button, type ContextMenuItem } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { reel } from '@/api/reel';
import type { FileBrief } from '@/api/types';
import { StateChip } from '@/components/ui/StateChip';
import { bytes, day, minutes, stamp } from '@/lib/format';
import type { TitleActions } from './actions';
import { MenuButton } from './controls';
import { PlayLink } from './play';
import { isFuture, subtitleLanguages } from './words';

export function FilmFiles({ actions }: { actions: TitleActions }) {
  const { page } = actions;
  const t = page.title;

  if (page.files.length === 0) {
    let line = 'Reel has not found a release that fits the quality profile yet. It keeps looking.';
    if (!t.following) line = 'Not followed: Reel does not look for it. Follow it to have it downloaded.';
    else if (isFuture(t.digital_release)) line = `Digital release ${day(t.digital_release)}. Reel starts looking that day.`;
    else if (!t.digital_release && isFuture(t.release_date)) line = `In cinemas from ${day(t.release_date)}. Reel looks once it is out digitally.`;
    return (
      <div className="ti-file empty">
        <div className="ti-file-top">
          <StateChip state={page.state} progress={page.grabs[0]?.progress} />
          {t.digital_release && !isFuture(t.digital_release) && <span className="ti-quiet">Out digitally since {day(t.digital_release)}</span>}
        </div>
        <p className="ti-file-text">{line}</p>
        <div className="ti-file-acts">
          <Button size="sm" variant="secondary" icon={<LineIcon name="search" size={15} inherit />} onClick={() => actions.searchNow(t.title)}>
            Search now
          </Button>
          <Button size="sm" variant="secondary" onClick={() => actions.chooseRelease({ label: t.title })}>
            Choose release…
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="ti-files">
      {page.files.map((f) => (
        <FileCard key={f.id} file={f} actions={actions} />
      ))}
    </div>
  );
}

function FileCard({ file: f, actions }: { file: FileBrief; actions: TitleActions }) {
  const { page, run, reload } = actions;
  const subs = subtitleLanguages(
    f.subtitles.map((s) => s.language),
    f.embedded_subtitles,
  );
  const added = stamp(f.added_at);
  const items = (): ContextMenuItem[] => [
    { id: 'better', label: 'Search for a better release', line: 'search', onClick: () => actions.searchNow(page.title.title) },
    { id: 'choose', label: 'Choose release…', line: 'listchecks', onClick: () => actions.chooseRelease({ label: page.title.title }) },
    {
      id: 'subs',
      label: 'Look for subtitles',
      line: 'text',
      onClick: () =>
        void run(
          () => reel.searchSubtitles(f.id),
          (r) => (r.added.length ? `Subtitles added: ${r.added.join(', ').toUpperCase()}.` : 'No new subtitles found.'),
        ).then(() => reload()),
    },
    { id: 'fix', label: 'Fix subtitles…', line: 'text', onClick: () => actions.fixSubtitles(f.id) },
    { id: 'report', label: 'Report a problem…', line: 'flag', onClick: () => actions.reportProblem() },
    { id: 'delete', label: 'Delete file…', line: 'trash', variant: 'danger', divider: true, onClick: () => actions.askDeleteFile(f, page.title.title) },
  ];
  const facts = [bytes(f.size), f.duration > 0 ? minutes(f.duration) : '', added ? `added ${added.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })}` : ''].filter(Boolean);

  return (
    <div className="ti-file">
      <div className="ti-file-top">
        <span className="reel-chip plain" data-state="available">
          {f.quality || 'Unknown quality'}
        </span>
        <span className="ti-file-facts">{facts.join(' · ')}</span>
      </div>
      {f.summary && <p className="ti-file-text">{f.summary}</p>}
      <dl className="ti-file-dl">
        {f.audio && f.audio.length > 0 && (
          <>
            <dt>Audio</dt>
            <dd>{f.audio.join(', ')}</dd>
          </>
        )}
        <dt>Subtitles</dt>
        <dd>{subs || 'None yet'}</dd>
        {f.release && (
          <>
            <dt>Release</dt>
            <dd className="reel-mono ti-break">{f.release}</dd>
          </>
        )}
        <dt>File</dt>
        <dd className="reel-mono ti-break">{f.path}</dd>
      </dl>
      <div className="ti-file-acts">
        <PlayLink fileId={f.id} className="ti-btn primary">
          <LineIcon name="play" size={15} inherit />
          {page.position > 0 && !page.watched ? 'Resume' : 'Play'}
        </PlayLink>
        <MenuButton items={items} label="Actions for this file" ariaLabel="More for this file" className="ti-round">
          <LineIcon name="more" size={18} inherit />
        </MenuButton>
      </div>
    </div>
  );
}
