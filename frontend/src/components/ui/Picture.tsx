/**
 * @file Picture.tsx
 * @description A TMDB picture through Reel's cache (/images), lazy-loaded, with the title written on a quiet tile
 * while it loads or when there is none; the picture fades in once it has loaded. Optional state chip (top left) and progress meter (bottom).
 * Used by: Poster, WideCard, title pages, the player.
 */
import { useState, type ReactNode } from 'react';
import { imageUrl } from '@/api/client';

interface PictureProps {
  path: string | null | undefined;
  size?: string;
  shape?: 'poster' | 'wide' | 'free';
  alt: string;
  fallback?: string;
  chip?: ReactNode;
  progress?: number; // 0..1
  className?: string;
}

export function Picture({ path, size = 'w342', shape = 'poster', alt, fallback, chip, progress, className }: PictureProps) {
  const [failed, setFailed] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const src = imageUrl(path, size);
  return (
    <div className={`reel-pic ${shape === 'free' ? '' : shape}${className ? ` ${className}` : ''}`}>
      {src && !failed ? (
        <img src={src} alt={alt} loading="lazy" decoding="async" data-loaded={loaded || undefined} onLoad={() => setLoaded(true)} onError={() => setFailed(true)} />
      ) : (
        <div className="reel-pic-fallback" aria-hidden="true">
          {fallback ?? alt}
        </div>
      )}
      {chip}
      {progress !== undefined && progress > 0 && (
        <div className="reel-pic-meter" aria-hidden="true">
          <i style={{ width: `${Math.min(100, Math.round(progress * 100))}%` }} />
        </div>
      )}
    </div>
  );
}
