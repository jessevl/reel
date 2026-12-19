/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
/**
 * @file _app.search.tsx
 * @description /search is gone: search is the Ctrl+K palette. An old address (a bookmark, an installed shortcut, a
 * link with ?q=) lands on Discover with the palette open, holding the query.
 * Used by: the router.
 */
import { useEffect } from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { openSearch } from '@/components/search/searchStore';

function Redirect() {
  const { q } = Route.useSearch();
  const navigate = useNavigate();
  useEffect(() => {
    void navigate({ to: '/discover', replace: true }).then(() => openSearch(q));
  }, [navigate, q]);
  return null;
}

export const Route = createFileRoute('/_app/search')({
  validateSearch: (s: Record<string, unknown>): { q: string } => ({ q: typeof s.q === 'string' ? s.q : '' }),
  component: Redirect,
});
