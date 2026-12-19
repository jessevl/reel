/**
 * @file links.tsx
 * @description The one address of a title: /title/{series|film}/{tmdbId}, whether it is in the library or not. A link
 * that only knows the library id (a folder Reel could not match has no TMDB number, and some lists carry only the id)
 * goes to /title/{id}, which moves on to the TMDB address once it knows it. Person pages are /person/{id}.
 * Used by: Poster, DiscoverPoster, GrowCard, Tonight, Calendar, Activity, Search palette, the title and person pages.
 */
import { Link } from '@tanstack/react-router';
import type { AnchorHTMLAttributes, ReactNode } from 'react';
import type { Kind } from '@/api/types';

export interface TitleRef {
  kind: Kind;
  /** TMDB number; 0 or missing when the title has none (an unmatched folder). */
  tmdbId?: number;
  /** Library id: used only when there is no TMDB number. */
  id?: string;
}

type AnchorProps = Omit<AnchorHTMLAttributes<HTMLAnchorElement>, 'href' | 'children'>;

/** A real link to the title's page (a middle click opens a tab). Without any address it renders its children plainly. */
export function TitleLink({ kind, tmdbId, id, children, ...rest }: TitleRef & Omit<AnchorProps, 'id'> & { children: ReactNode }) {
  if (tmdbId && tmdbId > 0) {
    return (
      <Link to="/title/$kind/$tmdbId" params={{ kind, tmdbId: String(tmdbId) }} {...rest}>
        {children}
      </Link>
    );
  }
  if (id) {
    return (
      <Link to="/title/$id" params={{ id }} {...rest}>
        {children}
      </Link>
    );
  }
  return <span className={rest.className}>{children}</span>;
}

/** A link to a person's page. */
export function PersonLink({ id, children, ...rest }: { id: number; children: ReactNode } & Omit<AnchorProps, 'id'>) {
  return (
    <Link to="/person/$id" params={{ id: String(id) }} {...rest}>
      {children}
    </Link>
  );
}
