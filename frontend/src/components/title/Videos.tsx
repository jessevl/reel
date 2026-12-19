/**
 * @file Videos.tsx
 * @description "Trailers and clips": TMDB's YouTube trailers, teasers, clips and featurettes as 16:9 cards (the
 * title's backdrop, a play mark, the kind). Pressing one plays it in place of its card, with Full screen and Close; only one
 * plays at a time and none plays until pressed.
 * Used by: TitleScreen, OutsideTitle.
 */
import { useState } from 'react';
import { LineIcon } from '@frameer/icons';
import { imageUrl } from '@/api/client';
import type { Video } from '@/api/types';
import { Row } from '@/components/ui/Bar';
import { Shelf } from '@/components/ui/Shelf';
import { Trailer } from '@/components/ui/Trailer';

const KIND: Record<Video['type'], string> = { Trailer: 'Trailer', Teaser: 'Teaser', Clip: 'Clip', Featurette: 'Featurette' };

// The cards show the title's own backdrop, each from another spot: YouTube's stills would come from Google's servers on
// every page view, before anyone chose to play anything.
const SPOTS = ['50% 30%', '15% 40%', '85% 25%', '50% 80%', '30% 60%', '70% 50%'];

export function VideosRow({ videos, title, backdrop }: { videos: Video[] | null | undefined; title: string; backdrop: string }) {
  const [playing, setPlaying] = useState<string | null>(null);
  const list = videos ?? [];
  if (list.length === 0) return null;
  return (
    <Row title="Trailers and clips" note="Plays here; full screen from the player">
      <Shelf size="wide" list label="Trailers and clips" className="ti-videos">
        {list.map((v, i) => (
          <li key={v.key} className="ti-video">
            {playing === v.key ? (
              <Trailer videoKey={v.key} title={`${title}: ${v.name}`} fullscreen onClose={() => setPlaying(null)} className="ti-video-player" />
            ) : (
              <button type="button" className="ti-video-card" onClick={() => setPlaying(v.key)} aria-label={`Play ${v.name}`}>
                {backdrop && <img src={imageUrl(backdrop, 'w780')} alt="" loading="lazy" decoding="async" style={{ objectPosition: SPOTS[i % SPOTS.length] }} />}
                <span className="ti-video-play" aria-hidden="true">
                  <LineIcon name="play" size={18} inherit />
                </span>
                <span className="ti-video-kind">{KIND[v.type] ?? v.type}</span>
              </button>
            )}
            <div className="ti-video-name" title={v.name}>
              {v.name}
            </div>
          </li>
        ))}
      </Shelf>
    </Row>
  );
}
