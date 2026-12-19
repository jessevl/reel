/**
 * @file Poster.tsx
 * @description A poster that links somewhere: the picture with its state chip, then the title and a line under it
 * (year, rating, reason). Every title links to its one page, /title/{kind}/{tmdbId} (a library id only for a folder
 * without a TMDB number).
 * Used by: Discover, Series, Films, search, title pages (similar titles).
 */
import type { ReactNode } from 'react';
import type { Kind, State } from '@/api/types';
import { TitleLink } from '@/components/title/links';
import { Picture } from './Picture';
import { StateChip } from './StateChip';

export interface PosterProps {
  title: string;
  poster: string;
  kind: Kind;
  /** Library id: the address when there is no TMDB number. */
  id?: string;
  /** TMDB number: the title's address. */
  tmdbId?: number;
  state?: State;
  progress?: number;
  label?: string;
  sub?: ReactNode;
  onClick?: () => void;
}

export function Poster({ title, poster, kind, id, tmdbId, state, progress, label, sub, onClick }: PosterProps) {
  const chip = state || label ? <StateChip state={state ?? 'muted'} progress={progress} label={label} /> : null;
  const body = (
    <>
      <Picture path={poster} alt={title} chip={chip} progress={state === 'downloading' && progress ? progress / 100 : undefined} />
      <div className="mt-1.5 min-w-0">
        <div className="truncate text-[13.5px] font-medium leading-snug text-[var(--ink)]">{title}</div>
        {sub && <div className="truncate text-[12px] text-[var(--ink-3)]">{sub}</div>}
      </div>
    </>
  );
  const cls = 'block min-w-0 rounded-[var(--reel-poster-radius)] outline-offset-4';
  if (onClick) {
    return (
      <button type="button" className={`${cls} text-left`} onClick={onClick}>
        {body}
      </button>
    );
  }
  return (
    <TitleLink kind={kind} tmdbId={tmdbId} id={id} className={cls}>
      {body}
    </TitleLink>
  );
}
