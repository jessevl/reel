/**
 * @file play.tsx
 * @description A real link to the player that navigates inside the app; a middle click or Cmd-click still opens a
 * new tab, because it is a plain `<a href>` underneath.
 * Used by: TonightScreen (cards and posters), TitleHero, EpisodeRow, FilmFiles.
 */
import type { AnchorHTMLAttributes, MouseEvent, ReactNode } from 'react';
import { playHref, usePlay } from './playing';

interface PlayLinkProps extends Omit<AnchorHTMLAttributes<HTMLAnchorElement>, 'href'> {
  fileId: string;
  episodeId?: string;
  children: ReactNode;
}

export function PlayLink({ fileId, episodeId, children, onClick, ...rest }: PlayLinkProps) {
  const play = usePlay();
  const href = playHref(fileId, episodeId);
  const click = (e: MouseEvent<HTMLAnchorElement>) => {
    onClick?.(e);
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    play(fileId, episodeId);
  };
  return (
    <a href={href} onClick={click} {...rest}>
      {children}
    </a>
  );
}
