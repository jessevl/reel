/**
 * @file Trailer.tsx
 * @description A YouTube trailer played in place, only ever after someone pressed a Trailer or play control (the
 * household's rule: nothing plays by itself, not on hover, not in a banner). It uses YouTube's privacy-enhanced embed
 * (youtube-nocookie.com) with sound, since the person asked for it; Close (or Escape) stops it, and Full screen asks
 * the browser to fill the screen with it.
 * Used by: HeroShell (the title hero), Videos (Trailers and clips), GrowCard (Discover).
 */
import { useEffect, useRef } from 'react';
import { LineIcon } from '@frameer/icons';

/** The privacy-enhanced embed address; autoplay is fine here because it only mounts after a press. */
function embedUrl(key: string): string {
  const q = new URLSearchParams({ autoplay: '1', rel: '0', playsinline: '1', modestbranding: '1' });
  return `https://www.youtube-nocookie.com/embed/${encodeURIComponent(key)}?${q.toString()}`;
}

interface TrailerProps {
  videoKey: string;
  /** What plays, for assistive technology ("Severance: trailer"). */
  title: string;
  onClose?: () => void;
  /** Show a Full screen button (the embed has its own too). */
  fullscreen?: boolean;
  className?: string;
}

export function Trailer({ videoKey, title, onClose, fullscreen, className }: TrailerProps) {
  const box = useRef<HTMLDivElement>(null);
  const closeRef = useRef(onClose);
  useEffect(() => {
    closeRef.current = onClose;
  });
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !document.fullscreenElement && closeRef.current) {
        e.stopPropagation();
        closeRef.current();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);
  return (
    <div ref={box} className={`reel-trailer ${className ?? ''}`}>
      <iframe
        src={embedUrl(videoKey)}
        title={title}
        allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
        allowFullScreen
        referrerPolicy="strict-origin-when-cross-origin"
      />
      <div className="reel-trailer-tools">
        {fullscreen && (
          <button type="button" className="reel-trailer-btn" aria-label="Full screen" title="Full screen" onClick={() => void box.current?.requestFullscreen?.()}>
            <LineIcon name="fullscreen" size={16} inherit />
          </button>
        )}
        {onClose && (
          <button type="button" className="reel-trailer-btn" aria-label="Close the trailer" title="Close" onClick={onClose}>
            <LineIcon name="close" size={16} inherit />
          </button>
        )}
      </div>
    </div>
  );
}
