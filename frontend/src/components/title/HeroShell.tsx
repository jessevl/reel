/**
 * @file HeroShell.tsx
 * @description The top of every title page, in the library or not: the backdrop (w1280) under a scrim, the poster in
 * the corner on a wide stage, the logo (or the name), the facts line, the ratings and the page's actions. A Trailer
 * button (when TMDB has one) plays it in the hero itself, over the picture, with Close; it never starts by itself.
 * On a phone the Trailer button sits in the hero's top right, as on the PhoneTitle board.
 * Used by: TitleHero (library titles), OutsideTitle (titles not in the library).
 */
import { useState, type ReactNode } from 'react';
import { LineIcon } from '@frameer/icons';
import { useIsMobile } from '@frameer/shell';
import { imageUrl } from '@/api/client';
import { Trailer } from '@/components/ui/Trailer';
import { RatingPills } from './Ratings';

interface HeroShellProps {
  title: string;
  backdrop: string;
  poster: string;
  logo: string;
  meta: string[];
  rating: number;
  votes: number;
  imdbId?: string;
  /** YouTube key of the trailer; without one there is no Trailer button. */
  trailer?: string;
  /** Controlled from outside when a menu also offers the trailer. */
  playing?: boolean;
  onPlaying?: (on: boolean) => void;
  children: ReactNode;
}

export function HeroShell({ title, backdrop, poster, logo, meta, rating, votes, imdbId, trailer, playing, onPlaying, children }: HeroShellProps) {
  const phone = useIsMobile();
  const [own, setOwn] = useState(false);
  const [logoFailed, setLogoFailed] = useState(false);
  const on = (playing ?? own) && !!trailer;
  const set = (v: boolean) => (onPlaying ? onPlaying(v) : setOwn(v));
  const pic = imageUrl(backdrop, 'w1280');
  const logoSrc = logo && !logoFailed ? imageUrl(logo, 'w500') : '';
  const trailerButton = trailer ? (
    <button type="button" className={`ti-hbtn ti-trailer-btn${phone ? ' corner' : ''}`} onClick={() => set(true)} aria-label={`Play the trailer of ${title}`}>
      <LineIcon name="play" size={phone ? 13 : 16} inherit />
      Trailer
    </button>
  ) : null;

  return (
    <header className={`ti-hero${on ? ' playing' : ''}`}>
      {pic && <img className="ti-hero-pic" src={pic} alt="" decoding="async" />}
      <div className="ti-hero-scrim" aria-hidden="true" />
      {poster && <img className="ti-hero-poster" src={imageUrl(poster, 'w342')} alt="" decoding="async" />}
      {phone && trailerButton}
      <div className="ti-hero-body">
        {logoSrc ? (
          <h1 className="ti-hero-logo">
            <img src={logoSrc} alt={title} onError={() => setLogoFailed(true)} />
          </h1>
        ) : (
          <h1 className="ti-hero-title">{title}</h1>
        )}
        {meta.length > 0 && <p className="ti-hero-meta">{meta.join(' · ')}</p>}
        <RatingPills tmdb={rating} votes={votes} imdbId={imdbId || undefined} />
        <div className="ti-hero-acts">
          {children}
          {!phone && trailerButton}
        </div>
      </div>
      {on && trailer && <Trailer videoKey={trailer} title={`${title}: trailer`} onClose={() => set(false)} className="ti-hero-trailer" />}
    </header>
  );
}
