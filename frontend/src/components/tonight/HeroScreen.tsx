/**
 * @file HeroScreen.tsx
 * @description The picture in Tonight's opening band: what is playing or what plays next, as a wide frame of it (the
 * episode's still, else the title's backdrop) with a chip saying where it stands (Playing now when its progress moved
 * in the last minute, else Pick up or Next up), its name, and for something started the time left and a progress
 * meter. The frame plays it; it is a second way to the hero's Play button, so it stays out of the tab order. With
 * nothing to play it shows what comes out next (Airs Saturday) and leads to its page; with nothing at all, nothing.
 * Used by: TonightHero.
 */
import { useState, type ReactNode } from 'react';
import { LineIcon } from '@frameer/icons';
import { imageUrl } from '@/api/client';
import type { CalendarItem, ShelfItem } from '@/api/types';
import { PlayLink } from '@/components/title/play';
import { TitleLink } from '@/components/title/links';
import { minutes, relativeDay, stamp } from '@/lib/format';

/** Progress is saved every 10 s while something plays, so a minute without it means it stopped. */
const PLAYING_WINDOW_MS = 60_000;

export type HeroPick = { item: ShelfItem; resume: boolean };

function Frame({ path, title, chip, name, detail, progress, children }: { path: string; title: string; chip: string; name: string; detail?: string; progress?: number; children?: ReactNode }) {
  const [failed, setFailed] = useState(false);
  const src = imageUrl(path, 'w1280');
  return (
    <>
      {src && !failed ? <img className="tn-screen-pic" src={src} alt="" decoding="async" onError={() => setFailed(true)} /> : <span className="tn-screen-blank">{title}</span>}
      <span className="tn-screen-scrim" />
      <span className="tn-screen-chip">{chip}</span>
      {children}
      <span className="tn-screen-foot">
        <b>{name}</b>
        {detail ? <span>{detail}</span> : null}
      </span>
      {progress !== undefined && progress > 0 ? (
        <span className="tn-screen-meter">
          <i style={{ width: `${Math.min(100, Math.round(progress * 100))}%` }} />
        </span>
      ) : null}
    </>
  );
}

export function HeroScreen({ pick, upcoming }: { pick: HeroPick | null; upcoming?: CalendarItem }) {
  // The moment Tonight opened: whether something counts as playing is read once, like the rest of the screen.
  const [now] = useState(() => Date.now());
  if (pick) {
    const { item, resume } = pick;
    const moved = stamp(item.updated_at);
    const playing = resume && moved !== null && now - moved.getTime() < PLAYING_WINDOW_MS;
    const left = resume && item.duration > 0 ? Math.max(0, item.duration - item.position) : 0;
    const chip = playing ? 'Playing now' : resume ? 'Pick up' : 'Next up';
    const detail = [item.kind === 'series' ? item.subtitle : '', left > 0 ? `${minutes(left)} left` : ''].filter(Boolean).join(' · ');
    return (
      <PlayLink fileId={item.file_id} episodeId={item.episode_id || undefined} className="tn-screen" tabIndex={-1} aria-hidden="true" data-playing={playing || undefined}>
        <Frame path={item.still || item.backdrop} title={item.title} chip={chip} name={item.title} detail={detail} progress={resume && item.duration > 0 ? item.position / item.duration : undefined}>
          <span className="tn-screen-play">
            <LineIcon name="play" size={26} inherit />
          </span>
        </Frame>
      </PlayLink>
    );
  }
  if (upcoming) {
    const verb = upcoming.kind === 'film' ? 'Out' : 'Airs';
    const detail = upcoming.kind === 'episode' ? [upcoming.code, upcoming.name].filter(Boolean).join(' · ') : undefined;
    return (
      <TitleLink kind={upcoming.kind === 'film' ? 'film' : 'series'} id={upcoming.title_id} className="tn-screen" tabIndex={-1} aria-hidden="true">
        <Frame path={upcoming.backdrop} title={upcoming.title} chip={`${verb} ${relativeDay(upcoming.date).toLowerCase()}`} name={upcoming.title} detail={detail} />
      </TitleLink>
    );
  }
  return null;
}
