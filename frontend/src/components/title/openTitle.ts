/**
 * @file openTitle.ts
 * @description Navigating to a title's one page from code (menus, keys): /title/{kind}/{tmdbId}, or /title/{id} for a
 * folder without a TMDB number.
 * Used by: DiscoverPoster.
 */
import { useNavigate } from '@tanstack/react-router';
import { useCallback } from 'react';
import type { TitleRef } from './links';

/** Navigates to a title's page (menus, keyboard shortcuts). */
export function useOpenTitle(): (ref: TitleRef) => void {
  const navigate = useNavigate();
  return useCallback(
    (ref: TitleRef) => {
      if (ref.tmdbId && ref.tmdbId > 0) void navigate({ to: '/title/$kind/$tmdbId', params: { kind: ref.kind, tmdbId: String(ref.tmdbId) } });
      else if (ref.id) void navigate({ to: '/title/$id', params: { id: ref.id } });
    },
    [navigate],
  );
}

