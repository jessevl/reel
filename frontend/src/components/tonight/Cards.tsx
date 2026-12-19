/**
 * @file Cards.tsx
 * @description Tonight's two kinds of playable item. A wide 16:9 card (Continue watching, Next up): the backdrop or
 * the episode's still with the name over a scrim and, when started, the coral meter; under it the episode and what
 * is left ("31 min left", "Next", "New"). A poster (New in your library) with its reason as the chip. The picture is
 * the play link; the line under it is a separate link to the title page, so each target is one real link.
 * Used by: TonightScreen.
 */
import { LineIcon } from '@frameer/icons';
import type { ShelfItem } from '@/api/types';
import { Picture } from '@/components/ui/Picture';
import { StateChip } from '@/components/ui/StateChip';
import { PlayLink } from '@/components/title/play';
import { TitleLink } from '@/components/title/links';

function playLabel(item: ShelfItem, verb: string): string {
  return `${verb} ${item.title}${item.subtitle ? `, ${item.subtitle}` : ''}`;
}

export function WatchCard({ item, resume }: { item: ShelfItem; resume: boolean }) {
  const progress = resume && item.duration > 0 ? item.position / item.duration : undefined;
  const overlay = (
    <span className="tn-wcard-over" aria-hidden="true">
      <span className="tn-wcard-title">{item.title}</span>
      <span className="tn-wcard-play">
        <LineIcon name="play" size={20} inherit />
      </span>
    </span>
  );
  return (
    <div className="tn-wcard">
      <PlayLink fileId={item.file_id} episodeId={item.episode_id || undefined} className="tn-wcard-pic" aria-label={playLabel(item, resume ? 'Resume' : 'Play')}>
        <Picture path={item.backdrop || item.still} size="w780" shape="wide" alt="" fallback=" " chip={overlay} progress={progress} />
      </PlayLink>
      <div className="tn-wcard-meta">
        <TitleLink kind={item.kind} tmdbId={item.tmdb_id} id={item.title_id} className="tn-sublink">
          {item.subtitle || (item.kind === 'film' ? 'Film' : item.title)}
        </TitleLink>
        <span className="tn-reason">{item.reason}</span>
      </div>
    </div>
  );
}

export function NewPoster({ item }: { item: ShelfItem }) {
  return (
    <div className="tn-poster">
      <PlayLink fileId={item.file_id} episodeId={item.episode_id || undefined} className="tn-poster-pic" aria-label={playLabel(item, 'Play')}>
        <Picture path={item.poster} alt="" fallback={item.title} chip={item.reason ? <StateChip state="available" label={item.reason} /> : null} />
      </PlayLink>
      <TitleLink kind={item.kind} tmdbId={item.tmdb_id} id={item.title_id} className="tn-poster-title">
        {item.title}
      </TitleLink>
      {item.subtitle && <div className="tn-poster-sub">{item.subtitle}</div>}
    </div>
  );
}
